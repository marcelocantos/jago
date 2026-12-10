// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgval

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// supportedYear refuses dates Go and PostgreSQL write differently
// (before year 1, the "BC" era, or past year 9999).
func supportedYear(t time.Time) error {
	if t.Year() < 1 || t.Year() > 9999 {
		return fmt.Errorf("year %d is outside 1..9999", t.Year())
	}
	return nil
}

func dateText(s string) (string, error) {
	s = strings.TrimSpace(s)
	switch s {
	case "infinity", "-infinity":
		return "date:" + s, nil
	}
	if strings.HasSuffix(s, " BC") {
		return "", fmt.Errorf("BC dates are not supported")
	}
	if len(s) < 10 {
		return "", fmt.Errorf("bad date %q", s)
	}
	// pgjdbc may append a zone to a date; the date part is what counts.
	t, err := time.Parse("2006-01-02", s[:10])
	if err != nil {
		return "", err
	}
	return "date:" + t.Format("2006-01-02"), nil
}

func clockMicros(us int64) string {
	t := time.UnixMicro(us).UTC()
	s := trimFraction(t.Format("15:04:05.000000"))
	if us == 24*3600*1000000 {
		s = "24:00:00"
	}
	return s
}

func timeText(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "24:00:00" || s == "24:00" {
		return "time:24:00:00", nil
	}
	for _, layout := range []string{"15:04:05.999999999", "15:04:05", "15:04"} {
		if t, err := time.Parse(layout, s); err == nil {
			return "time:" + trimFraction(t.Format("15:04:05.000000")), nil
		}
	}
	return "", fmt.Errorf("bad time %q", s)
}

func formatOffset(east int) string {
	sign := "+"
	if east < 0 {
		sign, east = "-", -east
	}
	s := fmt.Sprintf("%s%02d:%02d", sign, east/3600, east/60%60)
	if east%60 != 0 {
		s += fmt.Sprintf(":%02d", east%60)
	}
	return s
}

func timetzText(s string) (string, error) {
	s = strings.TrimSpace(s)
	i := strings.LastIndexAny(s, "+-")
	if i < 0 {
		return "", fmt.Errorf("timetz %q has no zone", s)
	}
	clock, err := timeText(s[:i])
	if err != nil {
		return "", err
	}
	off, err := parseOffset(s[i:])
	if err != nil {
		return "", err
	}
	return "timetz:" + strings.TrimPrefix(clock, "time:") + formatOffset(off), nil
}

// parseOffset reads +hh, +hhmm, +hh:mm or +hh:mm:ss as seconds east.
func parseOffset(z string) (int, error) {
	sign := 1
	if z[0] == '-' {
		sign = -1
	}
	d := strings.ReplaceAll(z[1:], ":", "")
	var h, m, sec int
	var err error
	switch len(d) {
	case 1, 2:
		h, err = strconv.Atoi(d)
	case 4:
		h, err = strconv.Atoi(d[:2])
		if err == nil {
			m, err = strconv.Atoi(d[2:])
		}
	case 6:
		h, err = strconv.Atoi(d[:2])
		if err == nil {
			m, err = strconv.Atoi(d[2:4])
		}
		if err == nil {
			sec, err = strconv.Atoi(d[4:])
		}
	default:
		return 0, fmt.Errorf("bad zone %q", z)
	}
	if err != nil {
		return 0, fmt.Errorf("bad zone %q", z)
	}
	return sign * (h*3600 + m*60 + sec), nil
}

func timestampText(oid uint32, s string) (string, error) {
	prefix := "ts:"
	if oid == OIDTimestamptz {
		prefix = "tstz:"
	}
	t := strings.TrimSpace(s)
	switch strings.ToLower(t) {
	case "infinity", "+infinity":
		return prefix + "infinity", nil
	case "-infinity":
		return prefix + "-infinity", nil
	}
	if strings.HasSuffix(t, " BC") {
		return "", fmt.Errorf("BC timestamps are not supported")
	}
	ts, err := parseTimestamp(t, oid == OIDTimestamptz)
	if err != nil {
		return "", err
	}
	if err := supportedYear(ts); err != nil {
		return "", err
	}
	if oid == OIDTimestamptz {
		return prefix + formatUTC(ts), nil
	}
	return prefix + formatLocal(ts), nil
}

// parseTimestamp accepts PostgreSQL's output and the forms drivers send:
// a space or T between date and time, an optional fraction, and an
// optional zone as Z, +hh, +hhmm or +hh:mm. A zone on a timestamp
// without time zone is ignored, as PostgreSQL ignores it.
func parseTimestamp(s string, withZone bool) (time.Time, error) {
	s = strings.Replace(s, "T", " ", 1)
	zone := ""
	if strings.HasSuffix(s, "Z") {
		zone = "+00"
		s = strings.TrimSuffix(s, "Z")
	} else if i := strings.LastIndexAny(s, "+-"); i > 10 {
		zone = s[i:]
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	t, err := time.Parse("2006-01-02 15:04:05.999999999", s)
	if err != nil {
		t, err = time.Parse("2006-01-02 15:04", s)
		if err != nil {
			return time.Time{}, err
		}
	}
	if !withZone || zone == "" {
		return t, nil
	}
	off, err := parseOffset(zone)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(),
		time.FixedZone("", off)).UTC(), nil
}

func trimFraction(s string) string {
	if strings.IndexByte(s, '.') >= 0 {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	return s
}

func formatLocal(t time.Time) string {
	return trimFraction(t.Format("2006-01-02T15:04:05.000000"))
}

func formatUTC(t time.Time) string {
	return trimFraction(t.UTC().Format("2006-01-02T15:04:05.000000")) + "Z"
}

func formatInterval(months, days, us int64) string {
	return fmt.Sprintf("interval:%dmon%dd%dus", months, days, us)
}

const (
	usPerSecond = 1000000
	usPerMinute = 60 * usPerSecond
	usPerHour   = 60 * usPerMinute
	usPerDay    = 24 * usPerHour
)

var (
	isoIntervalRE = regexp.MustCompile(`^P(?:(-?[\d.]+)Y)?(?:(-?[\d.]+)M)?(?:(-?[\d.]+)W)?(?:(-?[\d.]+)D)?(?:T(?:(-?[\d.]+)H)?(?:(-?[\d.]+)M)?(?:(-?[\d.]+)S)?)?$`)
	clockRE       = regexp.MustCompile(`^([+-]?)(\d+):(\d{1,2})(?::(\d{1,2}(?:\.\d+)?))?$`)
	yearMonthRE   = regexp.MustCompile(`^([+-]?)(\d+)-(\d+)$`)
)

// intervalAcc accumulates an interval as PostgreSQL does: months, days
// and microseconds kept apart, fractions cascading down (a fractional
// month becomes days at 30 per month, a fractional day becomes time).
type intervalAcc struct {
	months, days *big.Rat
	us           *big.Rat
}

func (a *intervalAcc) add(unit string, v *big.Rat) error {
	r := func(n int64) *big.Rat { return new(big.Rat).SetInt64(n) }
	switch unit {
	case "millennium", "millennia", "millenniums", "mil", "mils":
		a.months.Add(a.months, new(big.Rat).Mul(v, r(12000)))
	case "century", "centuries", "cent", "c":
		a.months.Add(a.months, new(big.Rat).Mul(v, r(1200)))
	case "decade", "decades", "dec", "decs":
		a.months.Add(a.months, new(big.Rat).Mul(v, r(120)))
	case "year", "years", "yr", "yrs", "y":
		a.months.Add(a.months, new(big.Rat).Mul(v, r(12)))
	case "mon", "mons", "month", "months":
		a.months.Add(a.months, v)
	case "week", "weeks", "w":
		a.days.Add(a.days, new(big.Rat).Mul(v, r(7)))
	case "day", "days", "d":
		a.days.Add(a.days, v)
	case "hour", "hours", "hr", "hrs", "h":
		a.us.Add(a.us, new(big.Rat).Mul(v, r(usPerHour)))
	case "minute", "minutes", "min", "mins", "m":
		a.us.Add(a.us, new(big.Rat).Mul(v, r(usPerMinute)))
	case "second", "seconds", "sec", "secs", "s":
		a.us.Add(a.us, new(big.Rat).Mul(v, r(usPerSecond)))
	case "millisecond", "milliseconds", "msec", "msecs", "ms":
		a.us.Add(a.us, new(big.Rat).Mul(v, r(1000)))
	case "microsecond", "microseconds", "usec", "usecs", "us":
		a.us.Add(a.us, v)
	default:
		return fmt.Errorf("unknown interval unit %q", unit)
	}
	return nil
}

func (a *intervalAcc) clock(sign string, h, m, sec string) error {
	v := new(big.Rat)
	hv, _ := new(big.Rat).SetString(h)
	mv, _ := new(big.Rat).SetString(m)
	v.Add(v, new(big.Rat).Mul(hv, big.NewRat(usPerHour, 1)))
	v.Add(v, new(big.Rat).Mul(mv, big.NewRat(usPerMinute, 1)))
	if sec != "" {
		sv, ok := new(big.Rat).SetString(sec)
		if !ok {
			return fmt.Errorf("bad seconds %q", sec)
		}
		v.Add(v, new(big.Rat).Mul(sv, big.NewRat(usPerSecond, 1)))
	}
	if sign == "-" {
		v.Neg(v)
	}
	a.us.Add(a.us, v)
	return nil
}

func (a *intervalAcc) result(negate bool) (string, error) {
	// Cascade fractions: months → days (30), days → microseconds.
	mInt := new(big.Int).Quo(a.months.Num(), a.months.Denom())
	mFrac := new(big.Rat).Sub(a.months, new(big.Rat).SetInt(mInt))
	days := new(big.Rat).Add(a.days, new(big.Rat).Mul(mFrac, big.NewRat(30, 1)))
	dInt := new(big.Int).Quo(days.Num(), days.Denom())
	dFrac := new(big.Rat).Sub(days, new(big.Rat).SetInt(dInt))
	us := new(big.Rat).Add(a.us, new(big.Rat).Mul(dFrac, big.NewRat(usPerDay, 1)))
	usInt := new(big.Int).Quo(us.Num(), us.Denom())
	if new(big.Rat).SetInt(usInt).Cmp(us) != 0 {
		// PostgreSQL rounds below a microsecond.
		f, _ := us.Float64()
		usInt = big.NewInt(int64(math.Round(f)))
	}
	if !mInt.IsInt64() || !dInt.IsInt64() || !usInt.IsInt64() {
		return "", fmt.Errorf("interval out of range")
	}
	m, d, u := mInt.Int64(), dInt.Int64(), usInt.Int64()
	if negate {
		m, d, u = -m, -d, -u
	}
	return formatInterval(m, d, u), nil
}

// intervalText reads every interval output style (postgres,
// postgres_verbose, sql_standard, iso_8601) and the forms drivers send
// (pgjdbc's "1 years 2 mons 3 days 4 hours 0 mins 0.0 secs").
func intervalText(s string) (string, error) {
	t := strings.TrimSpace(s)
	acc := &intervalAcc{months: new(big.Rat), days: new(big.Rat), us: new(big.Rat)}
	if m := isoIntervalRE.FindStringSubmatch(t); m != nil && t != "P" {
		units := []string{"year", "mon", "week", "day", "hour", "minute", "second"}
		for i, u := range units {
			if m[i+1] == "" {
				continue
			}
			v, ok := new(big.Rat).SetString(m[i+1])
			if !ok {
				return "", fmt.Errorf("bad interval %q", s)
			}
			if err := acc.add(u, v); err != nil {
				return "", err
			}
		}
		return acc.result(false)
	}
	negate := false
	t = strings.TrimPrefix(t, "@")
	fields := strings.Fields(t)
	if len(fields) > 0 && strings.EqualFold(fields[len(fields)-1], "ago") {
		negate = true
		fields = fields[:len(fields)-1]
	}
	if len(fields) == 0 {
		return "", fmt.Errorf("empty interval")
	}
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if m := clockRE.FindStringSubmatch(f); m != nil {
			if err := acc.clock(m[1], m[2], m[3], m[4]); err != nil {
				return "", err
			}
			continue
		}
		if m := yearMonthRE.FindStringSubmatch(f); m != nil {
			y, _ := new(big.Rat).SetString(m[2])
			mo, _ := new(big.Rat).SetString(m[3])
			months := new(big.Rat).Add(new(big.Rat).Mul(y, big.NewRat(12, 1)), mo)
			if m[1] == "-" {
				months.Neg(months)
			}
			acc.months.Add(acc.months, months)
			continue
		}
		// A number followed by a unit, or a number with its unit glued on
		// ("4h"), or a bare number (sql_standard days).
		num, unit := f, ""
		if j := strings.IndexFunc(f, func(r rune) bool { return (r < '0' || r > '9') && r != '.' && r != '-' && r != '+' }); j > 0 {
			num, unit = f[:j], f[j:]
		}
		v, ok := new(big.Rat).SetString(num)
		if !ok {
			return "", fmt.Errorf("bad interval field %q in %q", f, s)
		}
		if unit == "" && i+1 < len(fields) && clockRE.FindStringSubmatch(fields[i+1]) == nil {
			i++
			unit = fields[i]
		}
		if unit == "" {
			unit = "day" // sql_standard: "3 4:05:06" is 3 days 4:05:06
		}
		if err := acc.add(strings.ToLower(strings.TrimSuffix(unit, ",")), v); err != nil {
			return "", err
		}
	}
	return acc.result(negate)
}

// timeParseDate returns the day after an ISO date.
func timeParseDate(s string) (string, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", err
	}
	return t.AddDate(0, 0, 1).Format("2006-01-02"), nil
}
