// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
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
