package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	"radius/backend/internal/auth"
	"radius/backend/internal/secret"
	"radius/backend/internal/store"
	"radius/backend/internal/telnet"
)

const (
	terminalIdle       = 15 * time.Minute
	terminalMaxSession = 2 * time.Hour
	terminalLogLimit   = 100
	maxLoggedLine      = 500
)

var terminalUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 16384,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type OLTTerminalHandler struct {
	Store     *store.Store
	Box       *secret.Box
	JWTSecret []byte

	mu   sync.Mutex
	open map[int64]string
}

func (h *OLTTerminalHandler) claim(oltID int64, holder string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.open == nil {
		h.open = map[int64]string{}
	}
	if prev, busy := h.open[oltID]; busy {
		return prev, false
	}
	h.open[oltID] = holder
	return "", true
}

func (h *OLTTerminalHandler) release(oltID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.open, oltID)
}

type terminalMessage struct {
	Type string `json:"type"`
	Data string `json:"data"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

func (h *OLTTerminalHandler) OpenTerminal(w http.ResponseWriter, r *http.Request) {
	// Support ?token=... for browser WebSocket connections, or Bearer header.
	rawToken := strings.TrimSpace(r.URL.Query().Get("token"))
	if rawToken == "" {
		rawToken, _ = strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	claims, err := auth.ParseToken(h.JWTSecret, rawToken)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or missing token")
		return
	}
	if claims.Role != "superadmin" && claims.Role != "tenant_admin" && claims.Role != "operator" {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id OLT tidak valid")
		return
	}
	o, err := h.Store.GetOLT(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "OLT tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if claims.Role != "superadmin" && (claims.TenantID == nil || o.TenantID != *claims.TenantID) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	actor := fmt.Sprintf("user-%d", claims.UserID)
	if holder, ok := h.claim(o.ID, actor); !ok {
		writeError(w, http.StatusConflict, "terminal OLT ini sedang dipakai oleh "+holder)
		return
	}
	defer h.release(o.ID)

	ws, err := terminalUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()

	var wmu sync.Mutex
	send := func(kind int, p []byte) error {
		wmu.Lock()
		defer wmu.Unlock()
		_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return ws.WriteMessage(kind, p)
	}
	notice := func(msg string) {
		_ = send(websocket.BinaryMessage, []byte("\r\n\x1b[33m["+msg+"]\x1b[0m\r\n"))
	}
	audit := func(kind, text string) {
		oltID := o.ID
		if err := h.Store.AddTerminalLog(context.Background(), store.TerminalLog{
			OLTID: &oltID, OLTName: o.Name, Username: actor, Kind: kind, Text: text,
		}); err != nil {
			log.Printf("terminal: gagal mencatat log: %v", err)
		}
	}

	password, err := h.Box.Open(o.PasswordEnc)
	if err != nil {
		notice("kredensial OLT tidak bisa dibuka")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), terminalMaxSession)
	defer cancel()
	notice("menghubungkan ke " + o.Name + " (" + o.IP + ")…")
	s, err := telnet.Dial(ctx, net.JoinHostPort(o.IP, strconv.Itoa(o.TelnetPort)))
	if err != nil {
		notice(err.Error())
		return
	}
	defer s.Close()

	loginCtx, loginDone := context.WithTimeout(ctx, 30*time.Second)
	stopLogin := context.AfterFunc(loginCtx, func() { s.Close() })
	err = s.Login(o.Username, password)
	stopLogin()
	loginDone()
	if err != nil {
		notice("login gagal: " + err.Error())
		return
	}
	if c, err := strconv.Atoi(r.URL.Query().Get("cols")); err == nil {
		rows, _ := strconv.Atoi(r.URL.Query().Get("rows"))
		_ = s.Resize(c, rows)
	}
	started := time.Now()
	audit(store.TerminalOpen, "")
	defer func() { audit(store.TerminalClose, "durasi "+time.Since(started).Round(time.Second).String()) }()

	var atPassword atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		var tail []byte
		for {
			out, err := s.ReadOutput()
			if err != nil {
				if ctx.Err() == nil {
					notice("koneksi ke OLT ditutup")
				}
				return
			}
			tail = append(tail, out...)
			if len(tail) > 256 {
				tail = tail[len(tail)-256:]
			}
			atPassword.Store(telnet.IsPasswordPrompt(string(tail)))
			if err := send(websocket.BinaryMessage, out); err != nil {
				return
			}
		}
	}()
	_ = s.WriteInput([]byte("\r\n"))

	lines := &lineRecorder{}
	record := func(line string) {
		if atPassword.Load() {
			line = "[password disembunyikan]"
		}
		audit(store.TerminalCommand, line)
	}
	stopRead := context.AfterFunc(ctx, func() { ws.Close() })
	defer stopRead()

relay:
	for {
		_ = ws.SetReadDeadline(time.Now().Add(terminalIdle))
		_, data, err := ws.ReadMessage()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				notice(fmt.Sprintf("ditutup karena tidak ada input selama %d menit", int(terminalIdle.Minutes())))
			} else if ctx.Err() == context.DeadlineExceeded {
				notice("batas waktu sesi tercapai")
			}
			break relay
		}
		var m terminalMessage
		if err := json.Unmarshal(data, &m); err != nil {
			continue
		}
		switch m.Type {
		case "input":
			lines.feed(m.Data, record)
			if err := s.WriteInput([]byte(m.Data)); err != nil {
				break relay
			}
		case "resize":
			_ = s.Resize(m.Cols, m.Rows)
		}
	}
	cancel()
	s.Close()
	<-done
}

func (h *OLTTerminalHandler) TerminalLogs(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id OLT tidak valid")
		return
	}
	o, err := h.Store.GetOLT(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "OLT tidak ditemukan")
		return
	}
	scope, _ := auth.ResolveTenantScope(r)
	if scope != nil && o.TenantID != *scope {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	logs, err := h.Store.ListTerminalLogs(r.Context(), id, terminalLogLimit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if logs == nil {
		logs = []store.TerminalLog{}
	}
	writeJSON(w, http.StatusOK, logs)
}

type lineRecorder struct {
	buf []rune
	esc int
}

func (l *lineRecorder) feed(data string, emit func(string)) {
	for _, r := range data {
		switch {
		case l.esc == 1:
			if r == '[' || r == 'O' {
				l.esc = 2
			} else {
				l.esc = 0
			}
		case l.esc == 2:
			if r >= 0x40 && r <= 0x7e {
				l.esc = 0
			}
		case r == 0x1b:
			l.esc = 1
		case r == '\r' || r == '\n':
			if line := strings.TrimSpace(string(l.buf)); line != "" {
				if len([]rune(line)) > maxLoggedLine {
					line = string([]rune(line)[:maxLoggedLine]) + "…"
				}
				emit(line)
			}
			l.buf = l.buf[:0]
		case r == 0x7f || r == 0x08:
			if len(l.buf) > 0 {
				l.buf = l.buf[:len(l.buf)-1]
			}
		case r == 0x03 || r == 0x15:
			l.buf = l.buf[:0]
		case r == '\t':
			l.buf = append(l.buf, '⇥')
		case r >= 0x20:
			l.buf = append(l.buf, r)
		}
	}
}
