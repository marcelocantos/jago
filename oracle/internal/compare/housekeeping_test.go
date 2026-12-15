// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package compare

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/project"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

func exact(c *model.Case) *model.Case {
	c.SQLMode = suite.SQLExact
	return c
}

// withStatement adds a statement to the create step's transaction, as an
// oracle recorded it before D35 (classified as a read).
func withStatement(c *model.Case, sql string) *model.Case {
	c.SQL = append(c.SQL, model.Statement{Seq: 5, Step: 0, Tx: 1, Kind: "read", SQL: sql, Tags: []string{"SELECT 1"}})
	c.Tx[0].Statements = append(c.Tx[0].Statements, 5)
	project.Reclassify(c)
	return c
}

// TestCurrentCatalogIsHousekeeping is J46's control at the comparator: a
// candidate whose second process asks its driver for the catalog (the
// hybrid stand of petclinic) passes and the report names the statement;
// a statement that reads an application relation beside the catalog, or
// in its place, fails.
func TestCurrentCatalogIsHousekeeping(t *testing.T) {
	n, errs := DeriveNoise(exact(fixture(id1, ts1)), []*model.Case{exact(fixture(id2, ts2)), exact(fixture(id3, ts3))}, opts)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	ref := exact(fixture(id1, ts1))
	rep := CompareCase(ref, withStatement(exact(fixture(id4, ts4)), "select current_catalog"), n, opts)
	if rep.Result != model.ResultPass {
		t.Fatalf("an extra select current_catalog must be set aside: %+v", rep.Differences)
	}
	named := false
	for _, l := range rep.Leniencies {
		named = named || (l.What == "driver housekeeping" && strings.Contains(l.Residual, "select current_catalog"))
	}
	if !named {
		t.Errorf("the report must name the statement it set aside: %+v", rep.Leniencies)
	}
	for _, sql := range []string{
		"select current_catalog, amount from things",
		"select current_catalog from things",
		"select count(*) from things where current_catalog = 'x'",
		"select nextval('things_seq')",
	} {
		rep := CompareCase(ref, withStatement(exact(fixture(id4, ts4)), sql), n, opts)
		if rep.Result != model.ResultFail || rep.Differences[0].Channel != model.ChanSQL {
			t.Errorf("%q must be compared: %s %+v", sql, rep.Result, rep.Differences)
		}
	}
}

// TestSkippedPositionsAreListed: the third review's finding 9. Every
// position the recording holds and no view compares is in the report.
func TestSkippedPositionsAreListed(t *testing.T) {
	ref, cand := exact(fixture(id1, ts1)), exact(fixture(id4, ts4))
	cand.SQL[3].Fetches = 3
	n, _ := DeriveNoise(exact(fixture(id1, ts1)), []*model.Case{exact(fixture(id2, ts2))}, opts)
	rep := CompareCase(ref, cand, n, opts)
	if rep.Result != model.ResultPass {
		t.Fatalf("a fetch count is not compared: %+v", rep.Differences)
	}
	want := map[string]string{
		"order of response headers":   model.ChanHTTP,
		"each record's offset":        model.ChanMessage,
		"the rows each read returned": model.ChanSQL,
		"how many fetches":            model.ChanSQL,
	}
	for _, l := range rep.Leniencies {
		for what, ch := range want {
			if strings.HasPrefix(l.What, what) && l.Channel == ch {
				if what == "how many fetches" && !strings.Contains(l.Residual, "0 in the reference, 1 in the candidate") {
					t.Errorf("fetch counts: %+v", l)
				}
				delete(want, what)
			}
		}
	}
	if len(want) > 0 {
		t.Fatalf("not listed: %v in %+v", want, rep.Leniencies)
	}
}

// TestReclassifyRefusesWhatItCannotJudge: a statement an earlier oracle
// set aside outside any transaction and the current rule compares has no
// transaction to be judged in; the case is an error, never a pass.
func TestReclassifyRefusesWhatItCannotJudge(t *testing.T) {
	c := exact(fixture(id4, ts4))
	c.Housekeeping = append(c.Housekeeping, model.Statement{Seq: 6, Step: 1, Kind: "housekeeping",
		SQL: "select amount from things where tenant = current_setting('app.tenant')", Tags: []string{"SELECT 1"}})
	project.Reclassify(c)
	n, _ := DeriveNoise(exact(fixture(id1, ts1)), []*model.Case{exact(fixture(id2, ts2))}, opts)
	if rep := CompareCase(exact(fixture(id1, ts1)), c, n, opts); rep.Result != model.ResultError || !strings.Contains(rep.Error, "record the case again") {
		t.Fatalf("want an error naming the statement: %s %q", rep.Result, rep.Error)
	}
}
