// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

// TestStatusTableIsSpring holds status_table.go to the HttpStatus enums
// read out of real Spring (testdata/httpstatus, written by
// HttpStatusTable.java against each recorder build): for every code,
// the constant HttpStatus.resolve answers and its reason phrase, and
// for no other code anything. internal/genstatus regenerates the file.
func TestStatusTableIsSpring(t *testing.T) {
	for _, l := range []struct {
		file  string
		table map[int]statusEntry
		boot  string
	}{
		{"testdata/httpstatus/boot-3.5.json", statusBoot3, "3.5"},
		{"testdata/httpstatus/boot-4.0.json", statusBoot4, "4.0"},
	} {
		data, err := os.ReadFile(l.file)
		if err != nil {
			t.Fatal(err)
		}
		var dump struct {
			Constants []struct {
				Name   string
				Code   int
				Reason string
			}
			Resolve map[string]string
		}
		if err := json.Unmarshal(data, &dump); err != nil {
			t.Fatal(err)
		}
		reason := map[string]string{}
		for _, c := range dump.Constants {
			reason[c.Name] = c.Reason
		}
		if len(dump.Resolve) != len(l.table) {
			t.Errorf("%s: Spring resolves %d codes, the table has %d", l.boot, len(dump.Resolve), len(l.table))
		}
		for k, name := range dump.Resolve {
			code, _ := strconv.Atoi(k)
			if got := l.table[code]; got.name != name || got.reason != reason[name] {
				t.Errorf("%s: %d is %+v, Spring says %s %q", l.boot, code, got, name, reason[name])
			}
		}
	}
}

// TestStatusReasonPerLine: the reason phrase is the selected line's.
func TestStatusReasonPerLine(t *testing.T) {
	defer UseBoot("3.5")
	for _, c := range []struct {
		boot string
		code int
		want string
	}{
		{"3.5", 422, "Unprocessable Entity"}, {"4.0", 422, "Unprocessable Content"},
		{"3.5", 413, "Payload Too Large"}, {"4.0", 413, "Content Too Large"},
		{"3.5", 404, "Not Found"}, {"4.0", 404, "Not Found"},
	} {
		UseBoot(c.boot)
		if got := HttpStatus(c.code).GetReasonPhrase(); got != c.want {
			t.Errorf("Boot %s: HttpStatus(%d).getReasonPhrase() is %q, want %q", c.boot, c.code, got, c.want)
		}
		if got := problemTitle(&ProblemDetail{Status: c.code, Title: NullString}); got != c.want {
			t.Errorf("Boot %s: the title of a %d problem is %q, want %q", c.boot, c.code, got, c.want)
		}
	}
}
