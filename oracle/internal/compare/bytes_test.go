// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/oracle/internal/model"
)

// withRaw gives the create response the bytes it was parsed from.
func withRaw(c *model.Case, raw string) *model.Case {
	c.HTTP[0].Body.Raw = raw
	return c
}

func createJSON(id, ts string) string {
	return `{"id":"` + id + `","createdAt":"` + ts + `","amount":30.00}`
}

// TestBodiesAreComparedByteForByte (D54): a JSON body is compared as
// sent, not only as parsed. The 17 December review found generated Go
// bodies ending in a newline the JVM does not send, and the replay
// passed. A trailing newline, keys in another order, or an escaped "<"
// fail on HTTP; the same bytes with other generated values pass.
func TestBodiesAreComparedByteForByte(t *testing.T) {
	run := func(id, ts string, raw func(id, ts string) string) *model.Case {
		return withRaw(fixture(id, ts), raw(id, ts))
	}
	n, errs := DeriveNoise(run(id1, ts1, createJSON), []*model.Case{run(id2, ts2, createJSON), run(id3, ts3, createJSON)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	ref := func() *model.Case { return run(id1, ts1, createJSON) }
	if rep := CompareCase(ref(), run(id4, ts4, createJSON), n, opts); rep.Result != model.ResultPass {
		t.Fatalf("the same bytes with other generated values must pass: %+v", rep.Differences)
	}
	for name, raw := range map[string]func(id, ts string) string{
		"a trailing newline":  func(id, ts string) string { return createJSON(id, ts) + "\n" },
		"keys in other order": func(id, ts string) string { return `{"createdAt":"` + ts + `","id":"` + id + `","amount":30.00}` },
		"spaces after colons": func(id, ts string) string { return `{"id": "` + id + `","createdAt": "` + ts + `","amount": 30.00}` },
	} {
		rep := CompareCase(ref(), run(id4, ts4, raw), n, opts)
		if rep.Result != model.ResultFail || len(rep.Differences) == 0 || rep.Differences[0].Channel != model.ChanHTTP ||
			!strings.HasSuffix(rep.Differences[0].Path, "/layout") {
			t.Errorf("%s must fail on the HTTP body's layout: %s %+v", name, rep.Result, rep.Differences)
		}
	}

	// A string value written with an HTML escape is the same value in
	// other bytes.
	html := func(lt string) func(id, ts string) string {
		return func(id, ts string) string { return `{"id":"` + id + `","note":"a` + lt + `b","amount":30.00}` }
	}
	note := func(c *model.Case) *model.Case {
		v := c.HTTP[0].Body.Value.(map[string]any)
		delete(v, "createdAt")
		v["note"] = "a<b"
		return c
	}
	plain := func(id, ts string) *model.Case { return note(run(id, ts, html("<"))) }
	n2, errs := DeriveNoise(plain(id1, ts1), []*model.Case{plain(id2, ts2), plain(id3, ts3)}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if rep := CompareCase(plain(id1, ts1), note(run(id4, ts4, html("\\"+"u003c"))), n2, opts); rep.Result != model.ResultFail {
		t.Errorf("an HTML-escaped < must fail: %s %+v", rep.Result, rep.Differences)
	}

	// A reference recorded before D54 has no bytes to compare with.
	old := fixture(id1, ts1)
	if rep := CompareCase(old, run(id4, ts4, createJSON), n, opts); rep.Result != model.ResultError || !strings.Contains(rep.Error, "record") {
		t.Errorf("a reference without body bytes must be an error asking for a new recording: %s %q", rep.Result, rep.Error)
	}
}
