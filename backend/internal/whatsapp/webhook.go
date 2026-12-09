package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// VerifySignature checks GoWA's X-Hub-Signature-256 header ("sha256=<hex>"),
// an HMAC-SHA256 of the raw request body.
func VerifySignature(secret string, body []byte, header string) bool {
	if secret == "" {
		return false
	}
	got, err := hex.DecodeString(strings.TrimPrefix(strings.TrimSpace(header), "sha256="))
	if err != nil || len(got) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

// WebhookEvent is the envelope GoWA posts. SessionID is our device slot id
// (e.g. "tenant-3"); DeviceID is the WhatsApp JID.
type WebhookEvent struct {
	Event     string `json:"event"`
	DeviceID  string `json:"device_id"`
	SessionID string `json:"session_id"`
	Payload   struct {
		Code   interface{} `json:"code"`
		Reason string      `json:"reason"`
	} `json:"payload"`
}
