package raisecom

import (
	"fmt"
	"regexp"
	"strconv"
	"time"

	"radius/backend/internal/telnet"
)

var (
	// " Clock               : 2026-11-18 16:31:53"
	clockRe = regexp.MustCompile(`(?i)clock\s*:\s*(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})`)
	// "Current system time:  Nov-19-2026  12:43:33"
	clockMonthRe = regexp.MustCompile(`(?i)system\s+time\s*:\s*([A-Za-z]{3}-\d{1,2}-\d{4})\s+(\d{1,2}:\d{2}:\d{2})`)
	// " Time zone           : UTC +07:00"  or  "Timezone offset: +07:00:00"
	// (offset optional; defaults to UTC)
	clockZoneRe = regexp.MustCompile(`(?i)time\s*zone(?:\s+offset)?\s*:\s*\S*\s*([+-])(\d{1,2}):?(\d{2})`)
)

func readClock(s *telnet.Session, cfg Config) (time.Time, error) {
	out, err := s.Run(cfg.CmdClock)
	if err != nil {
		return time.Time{}, err
	}
	return parseClock(out)
}

// parseClock reads "show clock" into an absolute instant, applying the time
// zone offset the device reports so the result can be compared with the server
// clock regardless of either machine's zone.
func parseClock(out string) (time.Time, error) {
	var value, layout string
	if m := clockRe.FindStringSubmatch(out); m != nil {
		value, layout = m[1], "2006-01-02 15:04:05"
	} else if m := clockMonthRe.FindStringSubmatch(out); m != nil {
		value, layout = m[1]+" "+m[2], "Jan-2-2006 15:04:05"
	} else {
		return time.Time{}, fmt.Errorf("output %q tidak berisi jam yang dikenali: %q", "show clock", snippet(out))
	}
	offset := 0
	if z := clockZoneRe.FindStringSubmatch(out); z != nil {
		hh, _ := strconv.Atoi(z[2])
		mm, _ := strconv.Atoi(z[3])
		offset = (hh*60 + mm) * 60
		if z[1] == "-" {
			offset = -offset
		}
	}
	zone := time.FixedZone("OLT", offset)
	t, err := time.ParseInLocation(layout, value, zone)
	if err != nil {
		return time.Time{}, fmt.Errorf("jam OLT tidak valid: %w", err)
	}
	return t, nil
}
