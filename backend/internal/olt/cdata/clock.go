package cdata

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// DefaultCmdClock prints "2026-11-19 17:52:25 +0800 GMT".
const DefaultCmdClock = "show time"

// "2026-11-19 17:52:25 +0800 GMT"; the offset is optional (UTC without it).
var clockRe = regexp.MustCompile(`(\d{4}-\d{2}-\d{2})\s+(\d{1,2}:\d{2}:\d{2})(?:\s+([+-])(\d{2}):?(\d{2}))?`)

// parseClock reads "show time" into an absolute instant, applying the offset
// the device reports so it can be compared with the server clock.
func parseClock(out string) (time.Time, error) {
	m := clockRe.FindStringSubmatch(out)
	if m == nil {
		return time.Time{}, fmt.Errorf("output tidak berisi jam yang dikenali: %q", snippet(out))
	}
	offset := 0
	if m[3] != "" {
		hh, _ := strconv.Atoi(m[4])
		mm, _ := strconv.Atoi(m[5])
		offset = (hh*60 + mm) * 60
		if m[3] == "-" {
			offset = -offset
		}
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", m[1]+" "+m[2], time.FixedZone("OLT", offset))
	if err != nil {
		return time.Time{}, fmt.Errorf("jam OLT tidak valid: %w", err)
	}
	return t, nil
}
