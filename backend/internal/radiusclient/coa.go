package radiusclient

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"math/rand"
	"net"
	"time"
)

const (
	CodeDisconnectRequest = 40
	CodeDisconnectACK     = 41
	CodeDisconnectNAK     = 42

	AttrUserName        = 1
	AttrNASIPAddress    = 4
	AttrFramedIPAddress = 8
	AttrAcctSessionID   = 44
)

type DisconnectOptions struct {
	NASIP     string
	CoAPort   int
	Secret    string
	Username  string
	FramedIP  string
	SessionID string
	Timeout   time.Duration
}

// SendDisconnectRequest sends an RFC 3576 Disconnect-Request packet to the NAS.
func SendDisconnectRequest(ctx context.Context, opts DisconnectOptions) error {
	if opts.CoAPort <= 0 {
		opts.CoAPort = 3799
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 2 * time.Second
	}

	targetAddr := fmt.Sprintf("%s:%d", opts.NASIP, opts.CoAPort)
	conn, err := net.DialTimeout("udp", targetAddr, opts.Timeout)
	if err != nil {
		return fmt.Errorf("failed to dial NAS CoA port %s: %w", targetAddr, err)
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(opts.Timeout))

	identifier := byte(rand.Intn(256))

	// Build Attributes
	var attrs bytes.Buffer

	// 1. User-Name
	if opts.Username != "" {
		attrs.WriteByte(AttrUserName)
		attrs.WriteByte(byte(2 + len(opts.Username)))
		attrs.WriteString(opts.Username)
	}

	// 2. Framed-IP-Address
	if opts.FramedIP != "" {
		ip := net.ParseIP(opts.FramedIP).To4()
		if ip != nil {
			attrs.WriteByte(AttrFramedIPAddress)
			attrs.WriteByte(6)
			attrs.Write(ip)
		}
	}

	// 3. Acct-Session-Id
	if opts.SessionID != "" {
		attrs.WriteByte(AttrAcctSessionID)
		attrs.WriteByte(byte(2 + len(opts.SessionID)))
		attrs.WriteString(opts.SessionID)
	}

	attrBytes := attrs.Bytes()
	packetLen := uint16(20 + len(attrBytes))

	// Calculate Request Authenticator: MD5(Code + ID + Length + 16-zeros + Attributes + Secret)
	var hashBuf bytes.Buffer
	hashBuf.WriteByte(CodeDisconnectRequest)
	hashBuf.WriteByte(identifier)
	var lenBytes [2]byte
	binary.BigEndian.PutUint16(lenBytes[:], packetLen)
	hashBuf.Write(lenBytes[:])
	hashBuf.Write(make([]byte, 16)) // 16 zeros
	hashBuf.Write(attrBytes)
	hashBuf.WriteString(opts.Secret)

	authenticator := md5.Sum(hashBuf.Bytes())

	// Build final packet
	var packet bytes.Buffer
	packet.WriteByte(CodeDisconnectRequest)
	packet.WriteByte(identifier)
	packet.Write(lenBytes[:])
	packet.Write(authenticator[:])
	packet.Write(attrBytes)

	// Send UDP packet
	_, err = conn.Write(packet.Bytes())
	if err != nil {
		return fmt.Errorf("failed to send disconnect request: %w", err)
	}

	// Read response
	respBuf := make([]byte, 4096)
	n, err := conn.Read(respBuf)
	if err != nil {
		return fmt.Errorf("timeout waiting for CoA response from NAS %s: %w", targetAddr, err)
	}

	if n < 20 {
		return fmt.Errorf("malformed CoA response from NAS %s: packet too short", targetAddr)
	}

	respCode := respBuf[0]
	respID := respBuf[1]

	if respID != identifier {
		return fmt.Errorf("mismatched CoA identifier from NAS: expected %d, got %d", identifier, respID)
	}

	switch respCode {
	case CodeDisconnectACK:
		return nil // Success!
	case CodeDisconnectNAK:
		return fmt.Errorf("NAS returned Disconnect-NAK (session not found or rejected)")
	default:
		return fmt.Errorf("unexpected RADIUS response code %d from NAS", respCode)
	}
}
