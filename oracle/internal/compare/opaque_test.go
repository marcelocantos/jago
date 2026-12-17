// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/oracle/internal/model"
)

func withCookie(c *model.Case, cookie string) *model.Case {
	c.HTTP[1].Headers = map[string]string{"Set-Cookie": cookie}
	return c
}

// TestRandomIdShapeIsNotLearnt: a session id is random hex, so whether
// it starts with digits is chance. The 17 December PetClinic REST replay
// (owner-create-auth) had three reference ids that each began with
// digits; the candidate's began with a letter and was reported though
// nothing differed. A hex run is one token however its characters fall.
// A cookie of another name, or without its attributes, still fails.
func TestRandomIdShapeIsNotLearnt(t *testing.T) {
	opts := opts
	opts.AllResponseHeaders = true
	cookie := func(id string) string { return "JSESSIONID=" + id + "; Path=/petclinic; HttpOnly" }
	ref := func() *model.Case {
		return withCookie(exact(fixture(id1, ts1)), cookie("80577DB193D64EB45E1197D11195A923"))
	}
	n, errs := DeriveNoise(ref(), []*model.Case{
		withCookie(exact(fixture(id2, ts2)), cookie("797410B70A7BD9EFCA3E715D1ECA7C2A")),
		withCookie(exact(fixture(id3, ts3)), cookie("4927528DAD8D5FF3A7FA619DAF2EC0C1")),
	}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, id := range []string{"C457C2A834AB0185E7D63D9DF7C2C48B", "123456789ABCDEF0123456789ABCDEF0", "0FAB6EBD93EC938C23C62E1D57275875"} {
		if rep := CompareCase(ref(), withCookie(exact(fixture(id4, ts4)), cookie(id)), n, opts); rep.Result != model.ResultPass {
			t.Errorf("session id %s: %s %+v", id, rep.Result, rep.Differences)
		}
	}
	for name, c := range map[string]string{
		"another cookie name": "SESSION=C457C2A834AB0185E7D63D9DF7C2C48B; Path=/petclinic; HttpOnly",
		"another path":        "JSESSIONID=C457C2A834AB0185E7D63D9DF7C2C48B; Path=/; HttpOnly",
		"not HttpOnly":        "JSESSIONID=C457C2A834AB0185E7D63D9DF7C2C48B; Path=/petclinic",
	} {
		if rep := CompareCase(ref(), withCookie(exact(fixture(id4, ts4)), c), n, opts); rep.Result != model.ResultFail || rep.Differences[0].Channel != model.ChanHTTP {
			t.Errorf("%s must fail on http: %s %+v", name, rep.Result, rep.Differences)
		}
	}
}

// TestConstantPartOfAVaryingWordStaysCompared (D56): a word whose digits
// vary while its letters stay ("100px", "200px", "300px") learns which
// parts stay. A candidate that changes a constant part ("100em") fails;
// one that changes only the varying digits passes. A random id, whose
// parts fall differently in every run, still learns nothing (D52).
func TestConstantPartOfAVaryingWordStaysCompared(t *testing.T) {
	opts := opts
	opts.AllResponseHeaders = true
	with := func(c *model.Case, v string) *model.Case {
		c.HTTP[1].Headers = map[string]string{"X-Unit": v}
		return c
	}
	n, errs := DeriveNoise(with(exact(fixture(id1, ts1)), "100px"), []*model.Case{
		with(exact(fixture(id2, ts2)), "200px"),
		with(exact(fixture(id3, ts3)), "300px"),
	}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, v := range []string{"150px", "4000px", "1px"} {
		if rep := CompareCase(with(exact(fixture(id1, ts1)), "100px"), with(exact(fixture(id4, ts4)), v), n, opts); rep.Result != model.ResultPass {
			t.Errorf("%s: %s %+v", v, rep.Result, rep.Differences)
		}
	}
	for _, v := range []string{"100em", "100PX", "px100", "100px2", "abc"} {
		if rep := CompareCase(with(exact(fixture(id1, ts1)), "100px"), with(exact(fixture(id4, ts4)), v), n, opts); rep.Result != model.ResultFail || rep.Differences[0].Channel != model.ChanHTTP {
			t.Errorf("%s must fail on http: %s %+v", v, rep.Result, rep.Differences)
		}
	}
}

// TestFixedPartsAreNamedInTheReport: the report says which parts of a
// varying word were still compared.
func TestFixedPartsAreNamedInTheReport(t *testing.T) {
	opts := opts
	opts.AllResponseHeaders = true
	with := func(c *model.Case, v string) *model.Case {
		c.HTTP[1].Headers = map[string]string{"X-Unit": v}
		return c
	}
	n, errs := DeriveNoise(with(exact(fixture(id1, ts1)), "100px"), []*model.Case{
		with(exact(fixture(id2, ts2)), "200px"),
		with(exact(fixture(id3, ts3)), "300px"),
	}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	rep := CompareCase(with(exact(fixture(id1, ts1)), "100px"), with(exact(fixture(id4, ts4)), "150px"), n, opts)
	for _, l := range rep.Leniencies {
		if strings.Contains(l.Path, "X-Unit") || strings.Contains(l.Path, "x-unit") {
			if !strings.Contains(l.Check, `"px"`) {
				t.Errorf("the report must name the constant part: %+v", l)
			}
			return
		}
	}
	t.Errorf("no leniency for X-Unit: %+v", rep.Leniencies)
}
