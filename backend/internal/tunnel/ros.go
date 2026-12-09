package tunnel

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxWordLen = 16 << 20

type rosOptions struct {
	Host               string
	Port               int
	TLS                bool
	InsecureSkipVerify bool
	Username           string
	Password           string
	Timeout            time.Duration
}

type trapError struct {
	Message  string
	Category string
}

func (e *trapError) Error() string { return e.Message }

type rosRow map[string]string

func (r rosRow) Bool(key string) bool { return r[key] == "true" || r[key] == "yes" }

type rosClient struct {
	conn    net.Conn
	r       *bufio.Reader
	timeout time.Duration
}

func dialROS(ctx context.Context, o rosOptions) (*rosClient, error) {
	if o.Timeout == 0 {
		o.Timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()

	addr := net.JoinHostPort(o.Host, strconv.Itoa(o.Port))
	var conn net.Conn
	var err error
	if o.TLS {
		d := tls.Dialer{Config: &tls.Config{
			ServerName:         o.Host,
			InsecureSkipVerify: o.InsecureSkipVerify,
			MinVersion:         tls.VersionTLS12,
		}}
		conn, err = d.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return nil, fmt.Errorf("koneksi ke %s gagal: %w", addr, err)
	}
	c := &rosClient{conn: conn, r: bufio.NewReader(conn), timeout: o.Timeout}
	if err := c.login(ctx, o.Username, o.Password); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

func (c *rosClient) Close() error { return c.conn.Close() }

func (c *rosClient) login(ctx context.Context, user, pass string) error {
	_, done, err := c.exec(ctx, []string{"/login", "=name=" + user, "=password=" + pass})
	if err != nil {
		var trap *trapError
		if errors.As(err, &trap) {
			return fmt.Errorf("login ditolak: %s", trap.Message)
		}
		return fmt.Errorf("login gagal: %w", err)
	}
	if done["ret"] != "" {
		return errors.New("RouterOS terlalu lama: butuh versi 6.43 atau lebih baru")
	}
	return nil
}

func (c *rosClient) Print(ctx context.Context, path string, query map[string]string) ([]rosRow, error) {
	words := []string{path + "/print"}
	for _, k := range sortedKeys(query) {
		words = append(words, "?"+k+"="+query[k])
	}
	rows, _, err := c.exec(ctx, words)
	return rows, err
}

func (c *rosClient) Add(ctx context.Context, path string, attrs map[string]string) (string, error) {
	_, done, err := c.exec(ctx, append([]string{path + "/add"}, attrWords(attrs)...))
	return done["ret"], err
}

func (c *rosClient) Set(ctx context.Context, path, id string, attrs map[string]string) error {
	words := append([]string{path + "/set", "=.id=" + id}, attrWords(attrs)...)
	_, _, err := c.exec(ctx, words)
	return err
}

func (c *rosClient) Remove(ctx context.Context, path, id string) error {
	_, _, err := c.exec(ctx, []string{path + "/remove", "=.id=" + id})
	return err
}

func attrWords(attrs map[string]string) []string {
	words := make([]string, 0, len(attrs))
	for _, k := range sortedKeys(attrs) {
		words = append(words, "="+k+"="+attrs[k])
	}
	return words
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (c *rosClient) exec(ctx context.Context, words []string) ([]rosRow, rosRow, error) {
	deadline := time.Now().Add(c.timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := c.conn.SetDeadline(deadline); err != nil {
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() { c.conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	var out []byte
	for _, w := range words {
		out = appendWord(out, w)
	}
	out = append(out, 0)
	if _, err := c.conn.Write(out); err != nil {
		return nil, nil, err
	}

	var rows []rosRow
	var trap *trapError
	for {
		sentence, err := c.readSentence()
		if err != nil {
			return nil, nil, err
		}
		if len(sentence) == 0 {
			continue
		}
		attrs := parseAttrs(sentence[1:])
		switch sentence[0] {
		case "!re":
			rows = append(rows, attrs)
		case "!trap":
			if trap == nil {
				trap = &trapError{Message: attrs["message"], Category: attrs["category"]}
			}
		case "!fatal":
			msg := strings.Join(sentence[1:], " ")
			return nil, nil, fmt.Errorf("router memutus koneksi: %s", msg)
		case "!done":
			if trap != nil {
				return nil, attrs, trap
			}
			return rows, attrs, nil
		}
	}
}

func parseAttrs(words []string) rosRow {
	row := rosRow{}
	for _, w := range words {
		if !strings.HasPrefix(w, "=") {
			continue
		}
		if k, v, ok := strings.Cut(w[1:], "="); ok {
			row[k] = v
		}
	}
	return row
}

func (c *rosClient) readSentence() ([]string, error) {
	var words []string
	for {
		n, err := readLength(c.r)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return words, nil
		}
		if n > maxWordLen {
			return nil, fmt.Errorf("panjang word tidak wajar: %d", n)
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(c.r, buf); err != nil {
			return nil, err
		}
		words = append(words, string(buf))
	}
}

func appendWord(b []byte, w string) []byte {
	return append(appendLength(b, len(w)), w...)
}

func appendLength(b []byte, n int) []byte {
	switch {
	case n < 0x80:
		return append(b, byte(n))
	case n < 0x4000:
		return append(b, byte(n>>8)|0x80, byte(n))
	case n < 0x200000:
		return append(b, byte(n>>16)|0xC0, byte(n>>8), byte(n))
	case n < 0x10000000:
		return append(b, byte(n>>24)|0xE0, byte(n>>16), byte(n>>8), byte(n))
	default:
		return append(b, 0xF0, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	}
}

func readLength(r *bufio.Reader) (int, error) {
	first, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	var extra int
	var n int
	switch {
	case first&0x80 == 0:
		return int(first), nil
	case first&0xC0 == 0x80:
		extra, n = 1, int(first&^0xC0)
	case first&0xE0 == 0xC0:
		extra, n = 2, int(first&^0xE0)
	case first&0xF0 == 0xE0:
		extra, n = 3, int(first&^0xF0)
	case first == 0xF0:
		extra, n = 4, 0
	default:
		return 0, fmt.Errorf("byte panjang tidak valid: %#x", first)
	}
	for i := 0; i < extra; i++ {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		n = n<<8 | int(b)
	}
	return n, nil
}

func parseROSDuration(s string) (time.Duration, error) {
	if s == "" {
		return 0, errors.New("durasi kosong")
	}
	var total time.Duration
	units := map[string]time.Duration{
		"w": 7 * 24 * time.Hour, "d": 24 * time.Hour, "h": time.Hour,
		"m": time.Minute, "s": time.Second, "ms": time.Millisecond, "us": time.Microsecond,
	}
	for i := 0; i < len(s); {
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j == i {
			return 0, fmt.Errorf("durasi tidak valid: %q", s)
		}
		value, _ := strconv.Atoi(s[i:j])
		if j < len(s) && s[j] == ':' {
			parts := strings.Split(s[i:], ":")
			if len(parts) != 3 {
				return 0, fmt.Errorf("durasi tidak valid: %q", s)
			}
			h, e1 := strconv.Atoi(parts[0])
			m, e2 := strconv.Atoi(parts[1])
			sec, e3 := strconv.Atoi(parts[2])
			if e1 != nil || e2 != nil || e3 != nil {
				return 0, fmt.Errorf("durasi tidak valid: %q", s)
			}
			return total + time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second, nil
		}
		k := j
		for k < len(s) && (s[k] < '0' || s[k] > '9') {
			k++
		}
		unit, ok := units[s[j:k]]
		if !ok {
			return 0, fmt.Errorf("durasi tidak valid: %q", s)
		}
		total += time.Duration(value) * unit
		i = k
	}
	return total, nil
}
