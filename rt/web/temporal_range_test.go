// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"testing"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// A field wider than its range is a conversion failure, as Spring 7.1's
// TemporalAccessorParser on JDK 21 makes it, not a panic in the
// constructor the converter hands it to.
func TestTemporalRanges(t *testing.T) {
	jdk := webjava.JDK()
	for _, c := range []struct {
		kind          json.Kind
		pattern, text string
		ok            bool
	}{
		// The pattern yields no time, so Spring reads the ISO form.
		{json.KindLocalTime, "mm:nn", "00:00", true},
		{json.KindLocalTime, "HH:mm:ss.n", "01:02:03.1000000000000000000", false},
		{json.KindLocalDateTime, "uuuu-MM-dd HH:mm:ss.n", "2024-01-02 01:02:03.1000000000000000000", false},
		{json.KindLocalTime, "HH:mm:ss.n", "01:02:03.1000000000", false},
		{json.KindLocalTime, "HH:mm:ss.n", "01:02:03.999999999", true},
		{json.KindLocalTime, "HH:mm:ss[.n]", "00:00:01.1000000000", false},
		{json.KindLocalTime, "H:m:s", "1000000000000000000:0:0", false},
		{json.KindLocalDate, "uuuu-MM-dd", "+9999999999999999999-01-01", false},
		{json.KindInstant, "uuuu-MM-dd'T'HH:mmXXX", "+999999999-12-31T23:00-18:00", true},
		{json.KindInstant, "", "+9999999999-01-01T00:00:00Z", false},
		{json.KindInstant, "", "+1000000001-01-01T00:00:00Z", false},
		{json.KindInstant, "", "+1000000000-12-31T23:59:59Z", true},
	} {
		var format *web.DateFormat
		if c.pattern != "" {
			format = &web.DateFormat{Pattern: c.pattern}
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s %q: panic %v", c.pattern, c.text, p)
				}
			}()
			_, _, fail := web.Temporal(jdk, c.kind, format).Convert(c.text)
			if (fail == nil) != c.ok {
				t.Errorf("%s %q: converted %v, Spring %v", c.pattern, c.text, fail == nil, c.ok)
			}
		}()
	}
}
