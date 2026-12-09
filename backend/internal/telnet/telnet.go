// Package telnet is a minimal telnet client for network-device CLIs: option
// negotiation, login, pager handling and prompt detection.
package telnet

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
)

// ErrAuthFailed means the device rejected the username or password.
var ErrAuthFailed = errors.New("login ditolak perangkat: username atau password salah")

// ErrEnableFailed means the device refused privileged mode.
var ErrEnableFailed = errors.New("enable ditolak perangkat: password salah atau akun tidak punya akses")

const (
	maxOutput = 16 << 20
	tailSize  = 1024

	iac  = 255
	dont = 254
	do   = 253
	wont = 252
	will = 251
	sb   = 250
	se   = 240

	optEcho = 1
	optSGA  = 3
	optNAWS = 31

	// Reported window size. Some CLIs hard-wrap output at the terminal width,
	// so ask for one wider than any table row.
	windowWidth  = 512
	windowHeight = 100
)

const pagerText = `(?i)(?:-{2,}\s*more\b\s*(?:\([^)\n]*\))?\s*-*|press any key(?: to continue)?[^\n\w]*)`

var (
	ansiRe   = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	passRe   = regexp.MustCompile(`(?i)pass\s*word[^\n:]*:\s*$`)
	userRe   = regexp.MustCompile(`(?i)(?:login|user\s*name|user)\s*:\s*$`)
	shellRe  = regexp.MustCompile(`(?m)^[ \t]*([^\s>#][^\n>#]*)[>#] *\z`)
	configRe = regexp.MustCompile(`\([^)]*\)$`)
	pagerRe  = regexp.MustCompile(pagerText)
	pagerEnd = regexp.MustCompile(pagerText + `\s*\z`)
)

type iacState int

const (
	stData iacState = iota
	stIAC
	stOption
	stSub
	stSubIAC
)

// Session is one logged-in CLI session. It is not safe for concurrent use.
type Session struct {
	ctx      context.Context
	conn     net.Conn
	stop     func() bool
	state    iacState
	verb     byte
	promptRe *regexp.Regexp
	enabled  bool
}

// Dial connects to addr. Cancelling ctx aborts any in-flight read or write.
func Dial(ctx context.Context, addr string) (*Session, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("gagal terhubung ke %s: %w", addr, err)
	}
	return &Session{
		ctx:  ctx,
		conn: conn,
		stop: context.AfterFunc(ctx, func() { conn.Close() }),
	}, nil
}

func (s *Session) Close() error {
	s.stop()
	return s.conn.Close()
}

// Login answers the username and password prompts, then learns the device's
// shell prompt so that Run can recognise the end of command output.
func (s *Session) Login(username, password string) error {
	var buf []byte
	sentUser, sentPass := false, false
	for {
		chunk, err := s.read()
		if err != nil {
			if sentPass && s.ctx.Err() == nil {
				return ErrAuthFailed
			}
			return fmt.Errorf("gagal saat login: %w", err)
		}
		buf = append(buf, chunk...)
		text := sanitize(buf)
		switch {
		case passRe.MatchString(text):
			if sentPass {
				return ErrAuthFailed
			}
			if err := s.send(password + "\r\n"); err != nil {
				return err
			}
			sentPass, buf = true, nil
		case userRe.MatchString(text):
			if sentUser {
				return ErrAuthFailed
			}
			if err := s.send(username + "\r\n"); err != nil {
				return err
			}
			sentUser, buf = true, nil
		case sentPass:
			if m := shellRe.FindStringSubmatch(text); m != nil {
				host := configRe.ReplaceAllString(m[1], "")
				s.enabled = strings.HasSuffix(strings.TrimSpace(m[0]), "#")
				s.promptRe = regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(host) + `(?:\([^)\n]*\))?[>#] *\z`)
				return nil
			}
		}
	}
}

// Enable enters privileged mode, answering the password prompt if one appears.
// It does nothing when the session is already privileged.
func (s *Session) Enable(password string) error {
	if s.promptRe == nil {
		return errors.New("telnet: Enable dipanggil sebelum Login")
	}
	if s.enabled {
		return nil
	}
	if err := s.send("enable\r\n"); err != nil {
		return err
	}
	var buf []byte
	sentPass := false
	for {
		chunk, err := s.read()
		if err != nil {
			return fmt.Errorf("gagal saat enable: %w", err)
		}
		buf = append(buf, chunk...)
		text := sanitize(buf)
		if passRe.MatchString(text) {
			if sentPass {
				return ErrEnableFailed
			}
			if err := s.send(password + "\r\n"); err != nil {
				return err
			}
			sentPass, buf = true, nil
			continue
		}
		if m := s.promptRe.FindString(text); m != "" {
			if !strings.HasSuffix(strings.TrimSpace(m), "#") {
				return ErrEnableFailed
			}
			s.enabled = true
			return nil
		}
	}
}

// Run sends one command and returns its output without the echoed command,
// pager markers or trailing prompt. Prompts that differ only by privilege or
// config mode (host>, host#, host(config)#) are all recognised.
func (s *Session) Run(cmd string) (string, error) {
	if s.promptRe == nil {
		return "", errors.New("telnet: Run dipanggil sebelum Login")
	}
	if err := s.send(cmd + "\r\n"); err != nil {
		return "", err
	}
	var raw []byte
	scanFrom := 0
	for {
		chunk, err := s.read()
		if err != nil {
			return "", fmt.Errorf("gagal membaca output %q: %w", cmd, err)
		}
		raw = append(raw, chunk...)
		if len(raw) > maxOutput {
			return "", fmt.Errorf("output %q melebihi batas %d byte", cmd, maxOutput)
		}
		start := scanFrom
		if len(raw)-tailSize > start {
			start = len(raw) - tailSize
		}
		tail := sanitize(raw[start:])
		if s.promptRe.MatchString(tail) {
			return s.clean(raw, cmd), nil
		}
		if pagerEnd.MatchString(tail) {
			if err := s.send(" "); err != nil {
				return "", err
			}
			scanFrom = len(raw)
		}
	}
}

func (s *Session) clean(raw []byte, cmd string) string {
	out := pagerRe.ReplaceAllString(sanitize(raw), "")
	out = s.promptRe.ReplaceAllString(out, "")
	if first, rest, ok := strings.Cut(out, "\n"); ok && strings.TrimSpace(first) == strings.TrimSpace(cmd) {
		out = rest
	}
	return strings.TrimRight(out, " \t\n")
}

func (s *Session) send(text string) error {
	data := strings.ReplaceAll(text, "\xff", "\xff\xff")
	if _, err := s.conn.Write([]byte(data)); err != nil {
		return s.ioErr(err)
	}
	return nil
}

func (s *Session) read() ([]byte, error) {
	buf := make([]byte, 4096)
	for {
		n, err := s.conn.Read(buf)
		if n > 0 {
			data, ferr := s.filter(buf[:n])
			if ferr != nil {
				return nil, s.ioErr(ferr)
			}
			if len(data) > 0 {
				return data, nil
			}
		}
		if err != nil {
			return nil, s.ioErr(err)
		}
	}
}

func (s *Session) ioErr(err error) error {
	if ctxErr := s.ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

// filter strips telnet commands from data and answers option negotiation: it
// accepts the server's ECHO and SGA, reports a window size when asked, and
// refuses everything else.
func (s *Session) filter(in []byte) ([]byte, error) {
	out := make([]byte, 0, len(in))
	var reply []byte
	for _, b := range in {
		switch s.state {
		case stData:
			if b == iac {
				s.state = stIAC
			} else {
				out = append(out, b)
			}
		case stIAC:
			switch b {
			case iac:
				out = append(out, iac)
				s.state = stData
			case will, wont, do, dont:
				s.verb = b
				s.state = stOption
			case sb:
				s.state = stSub
			default:
				s.state = stData
			}
		case stOption:
			switch s.verb {
			case will:
				if b == optEcho || b == optSGA {
					reply = append(reply, iac, do, b)
				} else {
					reply = append(reply, iac, dont, b)
				}
			case do:
				if b == optNAWS {
					reply = append(reply, iac, will, optNAWS,
						iac, sb, optNAWS, windowWidth>>8, windowWidth&0xff, windowHeight>>8, windowHeight&0xff, iac, se)
				} else {
					reply = append(reply, iac, wont, b)
				}
			}
			s.state = stData
		case stSub:
			if b == iac {
				s.state = stSubIAC
			}
		case stSubIAC:
			if b == se {
				s.state = stData
			} else {
				s.state = stSub
			}
		}
	}
	if len(reply) > 0 {
		if _, err := s.conn.Write(reply); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// sanitize removes ANSI escapes, NUL and CR, and applies backspaces.
func sanitize(raw []byte) string {
	text := ansiRe.ReplaceAll(raw, nil)
	out := make([]byte, 0, len(text))
	for _, b := range text {
		switch b {
		case 0, '\r':
		case '\b':
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, b)
		}
	}
	return strings.ToValidUTF8(string(out), "")
}

// Interactive use (the web terminal), after Login: the caller relays raw bytes
// both ways while the session keeps answering telnet negotiation.

// ReadOutput returns the next chunk of device output, telnet commands removed
// and terminal escape sequences kept.
func (s *Session) ReadOutput() ([]byte, error) { return s.read() }

// WriteInput sends keystrokes as typed, escaping the telnet command byte.
func (s *Session) WriteInput(p []byte) error {
	return s.send(string(p))
}

// Resize reports a new terminal size (NAWS), for CLIs that wrap or page by it.
func (s *Session) Resize(cols, rows int) error {
	clamp := func(v int) int { return max(1, min(v, 1000)) }
	cols, rows = clamp(cols), clamp(rows)
	msg := []byte{iac, sb, optNAWS}
	for _, b := range []byte{byte(cols >> 8), byte(cols), byte(rows >> 8), byte(rows)} {
		msg = append(msg, b)
		if b == iac {
			msg = append(msg, iac)
		}
	}
	msg = append(msg, iac, se)
	if _, err := s.conn.Write(msg); err != nil {
		return s.ioErr(err)
	}
	return nil
}

// IsPasswordPrompt reports whether device output ends in a password prompt,
// so what is typed next can be kept out of logs.
func IsPasswordPrompt(output string) bool {
	return passRe.MatchString(sanitize([]byte(output)))
}
