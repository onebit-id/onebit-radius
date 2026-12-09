package whatsapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrDeviceNotFound is returned when GoWA has no device slot with that id.
var ErrDeviceNotFound = errors.New("whatsapp device not found")

// Client talks to a single GoWA (go-whatsapp-web-multidevice v9+) instance.
// Every tenant is one device slot inside that instance, addressed by its
// device id. The instance must only be reachable from this backend: its basic
// auth is global, so anyone holding it can send from any tenant's number.
type Client struct {
	baseURL   string
	basicAuth string // "user:pass"
	http      *http.Client
}

func NewClient(baseURL, basicAuth string) *Client {
	return &Client{
		baseURL:   strings.TrimRight(baseURL, "/"),
		basicAuth: basicAuth,
		http:      &http.Client{Timeout: 20 * time.Second},
	}
}

type envelope struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Results json.RawMessage `json:"results"`
}

// APIError is a non-2xx answer from GoWA.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("gowa %d %s: %s", e.Status, e.Code, e.Message)
	}
	return fmt.Sprintf("gowa http %d", e.Status)
}

func (c *Client) newRequest(ctx context.Context, method, path, deviceID string, body interface{}) (*http.Request, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if deviceID != "" {
		req.Header.Set("X-Device-Id", deviceID)
	}
	if c.basicAuth != "" {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.basicAuth)))
	}
	return req, nil
}

func (c *Client) do(ctx context.Context, method, path, deviceID string, body, out interface{}) error {
	req, err := c.newRequest(ctx, method, path, deviceID, body)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	var env envelope
	_ = json.Unmarshal(raw, &env)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := env.Message
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		// GoWA v9 answers an unknown device with 500 "device <id> not found".
		if resp.StatusCode == http.StatusNotFound ||
			(strings.HasPrefix(msg, "device ") && strings.HasSuffix(msg, " not found")) {
			return ErrDeviceNotFound
		}
		return &APIError{Status: resp.StatusCode, Code: env.Code, Message: msg}
	}
	if out != nil && len(env.Results) > 0 && string(env.Results) != "null" {
		if err := json.Unmarshal(env.Results, out); err != nil {
			return fmt.Errorf("gowa: decode results: %w", err)
		}
	}
	return nil
}

type Device struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	PhoneNumber string `json:"phone_number"`
	State       string `json:"state"`
	JID         string `json:"jid"`
}

// EnsureDevice creates the device slot if it does not exist yet.
func (c *Client) EnsureDevice(ctx context.Context, deviceID string) error {
	var d Device
	err := c.do(ctx, http.MethodGet, "/devices/"+url.PathEscape(deviceID), "", nil, &d)
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrDeviceNotFound) {
		return err
	}
	return c.do(ctx, http.MethodPost, "/devices", "", map[string]string{"device_id": deviceID}, nil)
}

func (c *Client) GetDevice(ctx context.Context, deviceID string) (Device, error) {
	var d Device
	err := c.do(ctx, http.MethodGet, "/devices/"+url.PathEscape(deviceID), "", nil, &d)
	return d, err
}

type DeviceStatus struct {
	IsConnected bool `json:"is_connected"`
	IsLoggedIn  bool `json:"is_logged_in"`
}

func (c *Client) Status(ctx context.Context, deviceID string) (DeviceStatus, error) {
	var s DeviceStatus
	err := c.do(ctx, http.MethodGet, "/devices/"+url.PathEscape(deviceID)+"/status", "", nil, &s)
	return s, err
}

// LoginQR asks GoWA for a fresh login QR and returns it as a PNG data URL, so
// the browser never needs to reach GoWA directly.
func (c *Client) LoginQR(ctx context.Context, deviceID string) (dataURL string, durationSec int, err error) {
	var res struct {
		QRLink     string `json:"qr_link"`
		QRDuration int    `json:"qr_duration"`
	}
	if err := c.do(ctx, http.MethodGet, "/devices/"+url.PathEscape(deviceID)+"/login", "", nil, &res); err != nil {
		return "", 0, err
	}
	if res.QRLink == "" {
		return "", 0, errors.New("gowa tidak mengembalikan QR")
	}
	// qr_link is built from GoWA's own idea of its host (often localhost), so
	// only keep its path and fetch it through our configured base URL.
	u, err := url.Parse(res.QRLink)
	if err != nil {
		return "", 0, fmt.Errorf("qr_link tidak valid: %w", err)
	}
	req, err := c.newRequest(ctx, http.MethodGet, u.Path, "", nil)
	if err != nil {
		return "", 0, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("gagal mengambil gambar QR (http %d)", resp.StatusCode)
	}
	img, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", 0, err
	}
	if res.QRDuration <= 0 {
		res.QRDuration = 30
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(img), res.QRDuration, nil
}

func (c *Client) Logout(ctx context.Context, deviceID string) error {
	return c.do(ctx, http.MethodPost, "/devices/"+url.PathEscape(deviceID)+"/logout", "", nil, nil)
}

func (c *Client) Reconnect(ctx context.Context, deviceID string) error {
	return c.do(ctx, http.MethodPost, "/devices/"+url.PathEscape(deviceID)+"/reconnect", "", nil, nil)
}

// IsOnWhatsApp checks whether msisdn (e.g. 6281234567890) has a WhatsApp account.
func (c *Client) IsOnWhatsApp(ctx context.Context, deviceID, msisdn string) (bool, error) {
	var res struct {
		IsOnWhatsApp bool `json:"is_on_whatsapp"`
	}
	err := c.do(ctx, http.MethodGet, "/user/check?phone="+url.QueryEscape(msisdn), deviceID, nil, &res)
	return res.IsOnWhatsApp, err
}

// SendText sends a plain text message and returns GoWA's message id.
func (c *Client) SendText(ctx context.Context, deviceID, msisdn, text string) (string, error) {
	var res struct {
		MessageID string `json:"message_id"`
	}
	err := c.do(ctx, http.MethodPost, "/send/message", deviceID, map[string]string{
		"phone":   msisdn + "@s.whatsapp.net",
		"message": text,
	}, &res)
	return res.MessageID, err
}
