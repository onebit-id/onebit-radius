package radiusserver

import (
	"bytes"
	"crypto/md5"
	"log"
	"net"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"layeh.com/radius"
	"layeh.com/radius/rfc2759"
	"layeh.com/radius/rfc2865"
	"layeh.com/radius/vendors/microsoft"
	"layeh.com/radius/vendors/mikrotik"

	"radius/goradius/internal/db"
)

func handleAccessRequest(w radius.ResponseWriter, r *radius.Request, pool *pgxpool.Pool) {
	username := rfc2865.UserName_GetString(r.Packet)

	host, _, err := net.SplitHostPort(r.RemoteAddr.String())
	if err != nil {
		log.Printf("access-request: bad remote addr %s: %v", r.RemoteAddr, err)
		return
	}

	nas, err := db.LookupNASByIP(r.Context(), pool, host)
	if err != nil || !nas.Enabled {
		log.Printf("access-reject for %s: NAS %s unknown or disabled", username, host)
		_ = w.Write(r.Response(radius.CodeAccessReject))
		return
	}

	user, err := db.LookupUserForAuth(r.Context(), pool, nas.TenantID, username)
	if err != nil {
		// If not a PPPoE user, check if it's a Hotspot Voucher
		voucher, vErr := db.LookupHotspotVoucherForAuth(r.Context(), pool, nas.TenantID, username)
		if vErr != nil {
			log.Printf("access-reject for %s: user or voucher not found", username)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}

		handleHotspotVoucherAuth(w, r, pool, nas.TenantID, username, voucher)
		return
	}

	if !user.Enabled || user.CustomerStatus == "Suspended" || user.CustomerStatus == "Terminated" {
		log.Printf("access-reject for %s: user disabled or status %s", username, user.CustomerStatus)
		_ = w.Write(r.Response(radius.CodeAccessReject))
		return
	}

	mschap2Response := microsoft.MSCHAP2Response_Get(r.Packet)
	chapPassword := rfc2865.CHAPPassword_Get(r.Packet)
	papPassword := rfc2865.UserPassword_GetString(r.Packet)

	var mschap2Success string

	if len(mschap2Response) == 50 {
		challenge := microsoft.MSCHAPChallenge_Get(r.Packet)
		if len(challenge) != 16 {
			log.Printf("access-reject for %s: invalid mschap challenge length", username)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}

		peerChallenge := mschap2Response[2:18]
		clientResponse := mschap2Response[26:50]

		expectedResponse, err := rfc2759.GenerateNTResponse(challenge, peerChallenge, []byte(username), []byte(user.Password))
		if err != nil || !bytes.Equal(clientResponse, expectedResponse) {
			log.Printf("access-reject for %s: bad mschapv2 password", username)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}

		mschap2SuccessString, err := rfc2759.GenerateAuthenticatorResponse(challenge, peerChallenge, expectedResponse, []byte(username), []byte(user.Password))
		if err != nil {
			log.Printf("access-reject for %s: failed to generate mschapv2 success: %v", username, err)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}
		mschap2Success = string([]byte{mschap2Response[0]}) + mschap2SuccessString
	} else if len(chapPassword) == 17 {
		chapID := chapPassword[0]
		chapHash := chapPassword[1:]

		challenge := rfc2865.CHAPChallenge_Get(r.Packet)
		if len(challenge) == 0 {
			challenge = r.Packet.Authenticator[:]
		}

		h := md5.New()
		h.Write([]byte{chapID})
		h.Write([]byte(user.Password))
		h.Write(challenge)
		expectedHash := h.Sum(nil)

		if !bytes.Equal(chapHash, expectedHash) {
			log.Printf("access-reject for %s: bad chap password", username)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}
	} else if papPassword != "" {
		if user.Password != papPassword {
			log.Printf("access-reject for %s: bad pap password", username)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}
	} else {
		log.Printf("access-reject for %s: no supported password attribute", username)
		_ = w.Write(r.Response(radius.CodeAccessReject))
		return
	}

	reply := r.Response(radius.CodeAccessAccept)

	// RFC 2869 Type 85: Acct-Interim-Interval (300 seconds / 5 minutes)
	// Instructs NAS (MikroTik) to send Accounting Interim-Update periodically.
	reply.Add(radius.Type(85), radius.NewInteger(300))

	if mschap2Success != "" {
		if err := microsoft.MSCHAP2Success_AddString(reply, mschap2Success); err != nil {
			log.Printf("access-request: failed to add mschap2 success for %s: %v", username, err)
		}
	}

	isIsolated := user.CustomerStatus == "Isolated"
	poolToUse := user.RemotePool
	if isIsolated && user.IsolirPool != nil && *user.IsolirPool != "" {
		poolToUse = user.IsolirPool
	}

	var allocatedIP string
	if !isIsolated && user.IPAddress != nil && *user.IPAddress != "" {
		allocatedIP = *user.IPAddress
	} else if poolToUse != nil && *poolToUse != "" {
		ipStr, err := db.AllocateIPFromPool(r.Context(), pool, nas.TenantID, *poolToUse)
		if err != nil {
			log.Printf("access-request for %s: failed to allocate IP from pool %s: %v", username, *poolToUse, err)
			log.Printf("falling back to NAS pool %s for %s", *poolToUse, username)
			if attr, err := radius.NewString(*poolToUse); err == nil {
				reply.Add(radius.Type(88), attr)
			}
		} else {
			allocatedIP = ipStr
			_ = db.UpdateFramedIP(r.Context(), pool, nas.TenantID, username, allocatedIP)
		}
	}

	if allocatedIP != "" {
		ip := net.ParseIP(allocatedIP)
		if ip == nil {
			log.Printf("access-reject for %s: invalid ip address %q", username, allocatedIP)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}
		if err := rfc2865.FramedIPAddress_Add(reply, ip); err != nil {
			log.Printf("access-request: failed to add framed ip for %s: %v", username, err)
		}
		if err := rfc2865.FramedProtocol_Add(reply, rfc2865.FramedProtocol_Value_PPP); err != nil {
			log.Printf("access-request: failed to add framed protocol for %s: %v", username, err)
		}
		if err := rfc2865.FramedIPNetmask_Add(reply, net.ParseIP("255.255.255.255")); err != nil {
			log.Printf("access-request: failed to add framed ip netmask for %s: %v", username, err)
		}
	}

	if user.RateLimit != nil && *user.RateLimit != "" {
		if err := mikrotik.MikrotikRateLimit_AddString(reply, *user.RateLimit); err != nil {
			log.Printf("access-request: failed to add rate limit for %s: %v", username, err)
		}
	}

	if user.ProfileName != nil && *user.ProfileName != "" {
		if err := mikrotik.MikrotikGroup_AddString(reply, *user.ProfileName); err != nil {
			log.Printf("access-request: failed to add mikrotik group (profile) for %s: %v", username, err)
		}
	}

	if user.CustomerStatus == "Isolated" {
		if err := mikrotik.MikrotikAddressList_AddString(reply, "ISOLIR"); err != nil {
			log.Printf("access-request: failed to add isolir address list for %s: %v", username, err)
		} else {
			log.Printf("access-request: applied Mikrotik-Address-List=ISOLIR for %s", username)
		}
	}

	profileStr := "-"
	if user.ProfileName != nil && *user.ProfileName != "" {
		profileStr = *user.ProfileName
	}
	if allocatedIP != "" {
		log.Printf("access-accept for %s (profile=%s, ip=%s, status=%s)", username, profileStr, allocatedIP, user.CustomerStatus)
	} else if user.RemotePool != nil && *user.RemotePool != "" {
		log.Printf("access-accept for %s (profile=%s, dynamic ip pool=%s, status=%s)", username, profileStr, *user.RemotePool, user.CustomerStatus)
	} else {
		log.Printf("access-accept for %s (profile=%s, dynamic ip via NAS pool, status=%s)", username, profileStr, user.CustomerStatus)
	}
	_ = w.Write(reply)
}

func handleHotspotVoucherAuth(w radius.ResponseWriter, r *radius.Request, pool *pgxpool.Pool, tenantID int64, username string, v *db.HotspotAuthVoucher) {
	now := time.Now()

	// 1. Check expiration
	if v.Status == "EXPIRED" || (v.ExpiresAt != nil && v.ExpiresAt.Before(now)) {
		log.Printf("access-reject for voucher %s: voucher expired", username)
		_ = w.Write(r.Response(radius.CodeAccessReject))
		return
	}

	// 2. Check quota limit if configured
	if v.QuotaBytes > 0 && (v.BytesIn+v.BytesOut) >= v.QuotaBytes {
		log.Printf("access-reject for voucher %s: quota limit exceeded", username)
		_ = w.Write(r.Response(radius.CodeAccessReject))
		return
	}

	// 3. Password Verification
	mschap2Response := microsoft.MSCHAP2Response_Get(r.Packet)
	chapPassword := rfc2865.CHAPPassword_Get(r.Packet)
	papPassword := rfc2865.UserPassword_GetString(r.Packet)

	var mschap2Success string

	if len(mschap2Response) == 50 {
		challenge := microsoft.MSCHAPChallenge_Get(r.Packet)
		if len(challenge) != 16 {
			log.Printf("access-reject for %s: invalid mschap challenge length", username)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}

		peerChallenge := mschap2Response[2:18]
		clientResponse := mschap2Response[26:50]

		expectedResponse, err := rfc2759.GenerateNTResponse(challenge, peerChallenge, []byte(username), []byte(v.Password))
		if err != nil || !bytes.Equal(clientResponse, expectedResponse) {
			log.Printf("access-reject for voucher %s: bad mschapv2 password", username)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}

		mschap2SuccessString, err := rfc2759.GenerateAuthenticatorResponse(challenge, peerChallenge, expectedResponse, []byte(username), []byte(v.Password))
		if err != nil {
			log.Printf("access-reject for %s: failed to generate mschapv2 success: %v", username, err)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}
		mschap2Success = string([]byte{mschap2Response[0]}) + mschap2SuccessString
	} else if len(chapPassword) == 17 {
		chapID := chapPassword[0]
		chapHash := chapPassword[1:]

		challenge := rfc2865.CHAPChallenge_Get(r.Packet)
		if len(challenge) == 0 {
			challenge = r.Packet.Authenticator[:]
		}

		h := md5.New()
		h.Write([]byte{chapID})
		h.Write([]byte(v.Password))
		h.Write(challenge)
		expectedHash := h.Sum(nil)

		if !bytes.Equal(chapHash, expectedHash) {
			log.Printf("access-reject for voucher %s: bad chap password", username)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}
	} else if papPassword != "" {
		if v.Password != papPassword && username != papPassword {
			log.Printf("access-reject for voucher %s: bad pap password", username)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}
	} else {
		// Single-code voucher mode (MikroTik hotspot standard where username is code and no password sent or empty password)
		if v.Password != "" && v.Password != username {
			log.Printf("access-reject for voucher %s: password required", username)
			_ = w.Write(r.Response(radius.CodeAccessReject))
			return
		}
	}

	// 4. Activate voucher if first login
	if v.FirstLogin == nil {
		_ = db.ActivateHotspotVoucherFirstLogin(r.Context(), pool, v.ID, v.ValiditySeconds)
	}

	// 5. Calculate remaining session timeout
	remainingSec := v.ValiditySeconds
	if v.ExpiresAt != nil {
		rem := int(v.ExpiresAt.Sub(now).Seconds())
		if rem > 0 {
			remainingSec = rem
		} else {
			remainingSec = 60
		}
	}

	reply := r.Response(radius.CodeAccessAccept)

	// RFC 2869 Type 85: Acct-Interim-Interval (300 seconds / 5 minutes)
	// Instructs NAS (MikroTik) to send Accounting Interim-Update periodically.
	reply.Add(radius.Type(85), radius.NewInteger(300))

	if mschap2Success != "" {
		_ = microsoft.MSCHAP2Success_AddString(reply, mschap2Success)
	}

	if v.RateLimit != "" {
		_ = mikrotik.MikrotikRateLimit_AddString(reply, v.RateLimit)
	}

	if v.ProfileName != "" {
		if err := mikrotik.MikrotikGroup_AddString(reply, v.ProfileName); err != nil {
			log.Printf("access-request: failed to add mikrotik group (profile) for voucher %s: %v", username, err)
		}
	}

	if remainingSec > 0 {
		_ = rfc2865.SessionTimeout_Add(reply, rfc2865.SessionTimeout(uint32(remainingSec)))
	}
	_ = rfc2865.IdleTimeout_Add(reply, 300) // 5 min idle timeout

	log.Printf("access-accept for hotspot voucher %s (profile=%s, timeout=%ds)", username, v.ProfileName, remainingSec)
	_ = w.Write(reply)
}

