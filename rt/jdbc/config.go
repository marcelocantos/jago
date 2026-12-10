// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

func fmtError(format string, args ...any) error {
	return fmt.Errorf("rt/jdbc: "+format, args...)
}

// Properties is the configuration the packs read. rt/config's
// *Environment is one: Get is Environment.getProperty, with Spring
// Boot's relaxed names, and Bind lists every name set below a prefix,
// spelt as its source spells it.
type Properties interface {
	Get(key string) (string, bool)
	Bind(prefix string) (map[string]string, error)
}

// uniform is the form in which Spring Boot's binder compares a
// property name with a bean property: lower case, without dashes or
// underscores. The dots go too, because a name from an environment
// variable has a dot wherever the variable had an underscore
// (SPRING_DATASOURCE_HIKARI_MAXIMUM_POOL_SIZE arrives as
// hikari.maximum.pool.size).
func uniform(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if r != '-' && r != '_' && r != '.' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// keyTable is the keys a pack knows below one prefix, in canonical
// kebab-case.
type keyTable struct {
	prefix string
	// implemented keys have an effect; noEffect keys are accepted and
	// change nothing a service or the database can observe; refused
	// keys are known and not implemented.
	implemented []string
	noEffect    []string
	refused     []string
	// maps are keys whose value is a map (free keys below them).
	maps []string
}

// bound is what a configuration sets below a prefix.
type bound struct {
	table *keyTable
	env   Properties
	// set holds the canonical keys present.
	set map[string]bool
	// maps holds the entries of map-valued keys, by canonical key.
	maps map[string]map[string]string
}

// bind lists what the configuration sets below the table's prefix,
// whatever relaxed spelling it uses (maximumPoolSize,
// maximum_pool_size, MAXIMUM-POOL-SIZE, an environment variable), and
// refuses by name a key that is not implemented or not known. Nothing
// under the prefix is ignored silently.
func (t *keyTable) bind(env Properties) (*bound, error) {
	b := &bound{table: t, env: env, set: map[string]bool{}, maps: map[string]map[string]string{}}
	if env == nil {
		return b, nil
	}
	canonical := map[string]string{}
	for _, k := range t.implemented {
		canonical[uniform(k)] = k
	}
	for _, k := range t.noEffect {
		canonical[uniform(k)] = k
	}
	refused := map[string]string{}
	for _, k := range t.refused {
		refused[uniform(k)] = k
	}
	raw, err := env.Bind(t.prefix)
	if err != nil {
		return nil, fmtError("%s: %v", t.prefix, err)
	}
	names := make([]string, 0, len(raw))
	for name := range raw {
		names = append(names, name)
	}
	sort.Strings(names)
next:
	for _, name := range names {
		u := uniform(name)
		if k, ok := canonical[u]; ok {
			b.set[k] = true
			continue
		}
		if k, ok := refused[u]; ok {
			return nil, fmtError("configuration key %s.%s is not supported", t.prefix, k)
		}
		// A map-valued key: its leading elements name the map, the
		// rest is the entry's own key.
		elements := strings.Split(name, ".")
		for _, m := range t.maps {
			for i := 1; i < len(elements); i++ {
				if uniform(strings.Join(elements[:i], ".")) == uniform(m) {
					if b.maps[m] == nil {
						b.maps[m] = map[string]string{}
					}
					b.maps[m][strings.Join(elements[i:], ".")] = raw[name]
					continue next
				}
			}
		}
		return nil, fmtError("configuration key %s.%s is not supported", t.prefix, name)
	}
	return b, nil
}

// get returns the value of a canonical key, by the configuration's own
// precedence among the spellings it was given in.
func (b *bound) get(keys ...string) (string, bool) {
	for _, k := range keys {
		if !b.set[k] {
			continue
		}
		if v, ok := b.env.Get(b.table.prefix + "." + k); ok {
			return v, true
		}
	}
	return "", false
}

// springBool is Spring's String to Boolean conversion
// (StringToBooleanConverter): true, on, yes, 1 and false, off, no, 0,
// in any case, surrounded by any white space.
func springBool(v string) (value, ok bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "on", "yes", "1":
		return true, true
	case "false", "off", "no", "0":
		return false, true
	}
	return false, false
}

func (b *bound) boolean(key string, def bool) (bool, error) {
	v, ok := b.get(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	value, ok := springBool(v)
	if !ok {
		return false, fmtError("%s.%s=%s is not a boolean", b.table.prefix, key, v)
	}
	return value, nil
}

// integer reads a whole number as Spring's NumberUtils.parseNumber
// does: white space anywhere is dropped, and 0x, 0X or # introduce
// hexadecimal.
func (b *bound) integer(key string) (int64, bool, error) {
	v, ok := b.get(key)
	if !ok {
		return 0, false, nil
	}
	text := strings.Join(strings.Fields(v), "")
	digits, base, sign := text, 10, ""
	if strings.HasPrefix(digits, "-") || strings.HasPrefix(digits, "+") {
		sign, digits = digits[:1], digits[1:]
	}
	switch {
	case strings.HasPrefix(digits, "0x"), strings.HasPrefix(digits, "0X"):
		digits, base = digits[2:], 16
	case strings.HasPrefix(digits, "#"):
		digits, base = digits[1:], 16
	}
	n, err := strconv.ParseInt(sign+digits, base, 64)
	if err != nil || digits == "" {
		return 0, false, fmtError("%s.%s=%s is not a number", b.table.prefix, key, v)
	}
	return n, true, nil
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
