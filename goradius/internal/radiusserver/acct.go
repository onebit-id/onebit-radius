package radiusserver

import (
	"fmt"
	"log"
	"net"

	"github.com/jackc/pgx/v5/pgxpool"
	"layeh.com/radius"
	"layeh.com/radius/rfc2865"
	"layeh.com/radius/rfc2866"

	"radius/goradius/internal/db"
)

func handleAccountingRequest(w radius.ResponseWriter, r *radius.Request, pool *pgxpool.Pool) {
	username := rfc2865.UserName_GetString(r.Packet)
	statusType := rfc2866.AcctStatusType_Get(r.Packet)

	host, _, err := net.SplitHostPort(r.RemoteAddr.String())
	if err != nil {
		log.Printf("accounting-request: bad remote addr %s: %v", r.RemoteAddr, err)
		_ = w.Write(r.Response(radius.CodeAccountingResponse))
		return
	}
	nas, err := db.LookupNASByIP(r.Context(), pool, host)
	if err != nil {
		log.Printf("accounting-request: unknown NAS %s, skipping update for %s", host, username)
		_ = w.Write(r.Response(radius.CodeAccountingResponse))
		return
	}

	sessionID := rfc2866.AcctSessionID_GetString(r.Packet)
	framedIP := ""
	if ip := rfc2865.FramedIPAddress_Get(r.Packet); ip != nil {
		framedIP = ip.String()
	}

	callingStationID := rfc2865.CallingStationID_GetString(r.Packet)
	calledStationID := rfc2865.CalledStationID_GetString(r.Packet)
	sessionTime := int64(rfc2866.AcctSessionTime_Get(r.Packet))

	inputOctets := int64(rfc2866.AcctInputOctets_Get(r.Packet))
	outputOctets := int64(rfc2866.AcctOutputOctets_Get(r.Packet))

	// Gigawords (RFC 2869 attributes 52 & 53)
	if attr, ok := r.Packet.Lookup(52); ok {
		if gw, err := radius.Integer(attr); err == nil {
			inputOctets += int64(gw) << 32
		}
	}
	if attr, ok := r.Packet.Lookup(53); ok {
		if gw, err := radius.Integer(attr); err == nil {
			outputOctets += int64(gw) << 32
		}
	}

	terminateCause := ""
	if tc := rfc2866.AcctTerminateCause_Get(r.Packet); tc != 0 {
		terminateCause = tc.String()
	}

	uniqueID := fmt.Sprintf("%s-%s-%s", host, username, sessionID)

	acctData := db.AcctData{
		SessionID:        sessionID,
		UniqueID:         uniqueID,
		Username:         username,
		NASIP:            host,
		FramedIP:         framedIP,
		CallingStationID: callingStationID,
		CalledStationID:  calledStationID,
		SessionTime:      sessionTime,
		InputOctets:      inputOctets,
		OutputOctets:     outputOctets,
		TerminateCause:   terminateCause,
		TenantID:         nas.TenantID,
	}

	switch statusType {
	case rfc2866.AcctStatusType_Value_Start:
		if err := db.RecordAcctStart(r.Context(), pool, acctData); err != nil {
			log.Printf("accounting-start: failed to record %s in radacct: %v", username, err)
		} else {
			log.Printf("accounting-start: %s online (ip=%s session=%s mac=%s)", username, framedIP, sessionID, callingStationID)
		}
	case rfc2866.AcctStatusType_Value_Stop:
		if err := db.RecordAcctStop(r.Context(), pool, acctData); err != nil {
			log.Printf("accounting-stop: failed to record %s in radacct: %v", username, err)
		} else {
			log.Printf("accounting-stop: %s offline (duration=%ds in=%d out=%d cause=%s)", username, sessionTime, inputOctets, outputOctets, terminateCause)
		}
	case rfc2866.AcctStatusType_Value_InterimUpdate:
		if err := db.RecordAcctInterim(r.Context(), pool, acctData); err != nil {
			log.Printf("accounting-interim: failed to update %s in radacct: %v", username, err)
		} else {
			log.Printf("accounting-interim: %s updated (time=%ds in=%d out=%d)", username, sessionTime, inputOctets, outputOctets)
		}
	default:
		log.Printf("accounting-request: %s status=%v (unhandled)", username, statusType)
	}

	_ = w.Write(r.Response(radius.CodeAccountingResponse))
}
