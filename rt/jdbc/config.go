// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func fmtError(format string, args ...any) error {
	return fmt.Errorf("rt/jdbc: "+format, args...)
}

// springSeconds reads a Spring Boot Duration property whose default
// unit is seconds: a plain number, a number with a unit suffix (ns,
// us, ms, s, m, h, d) or an ISO-8601 duration.
func springSeconds(v string) (int32, error) {
	v = strings.TrimSpace(v)
	if n, err := strconv.ParseInt(v, 10, 32); err == nil {
		return int32(n), nil
	}
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "p") || strings.HasPrefix(lower, "-p") || strings.HasPrefix(lower, "+p") {
		d, err := isoDuration(lower)
		if err != nil {
			return 0, fmtError("duration %q: %v", v, err)
		}
		return int32(d / time.Second), nil
	}
	units := []struct {
		suffix string
		unit   time.Duration
	}{{"ns", time.Nanosecond}, {"us", time.Microsecond}, {"ms", time.Millisecond}, {"s", time.Second},
		{"m", time.Minute}, {"h", time.Hour}, {"d", 24 * time.Hour}}
	for _, u := range units {
		if num, ok := strings.CutSuffix(lower, u.suffix); ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(num), 10, 64); err == nil {
				return int32(time.Duration(n) * u.unit / time.Second), nil
			}
		}
	}
	return 0, fmtError("%q is not a valid duration", v)
}

// isoDuration parses the day-time part of an ISO-8601 duration
// (PnDTnHnMn.nS), lower-cased.
func isoDuration(s string) (time.Duration, error) {
	neg := false
	if strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	} else {
		s = strings.TrimPrefix(s, "+")
	}
	s = strings.TrimPrefix(s, "p")
	var total time.Duration
	datePart, timePart, _ := strings.Cut(s, "t")
	take := func(part string, units map[byte]time.Duration) error {
		for part != "" {
			i := 0
			for i < len(part) && (part[i] == '-' || part[i] == '+' || part[i] == '.' || (part[i] >= '0' && part[i] <= '9')) {
				i++
			}
			if i == 0 || i == len(part) {
				return fmt.Errorf("malformed")
			}
			unit, ok := units[part[i]]
			if !ok {
				return fmt.Errorf("unsupported unit %q", part[i])
			}
			f, err := strconv.ParseFloat(part[:i], 64)
			if err != nil {
				return err
			}
			total += time.Duration(f * float64(unit))
			part = part[i+1:]
		}
		return nil
	}
	if err := take(datePart, map[byte]time.Duration{'d': 24 * time.Hour}); err != nil {
		return 0, err
	}
	if err := take(timePart, map[byte]time.Duration{'h': time.Hour, 'm': time.Minute, 's': time.Second}); err != nil {
		return 0, err
	}
	if neg {
		total = -total
	}
	return total, nil
}
