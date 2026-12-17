// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/packs"
)

// TestSqlDateWidensToUtilDate: a java.sql.Date, Time or Timestamp
// assigned to a java.util.Date is Java's widening, with no cast. The
// two have different Go types, and the translator used to emit a
// checkcast between them, which fails at run time ("java.sql.Date
// cannot be cast to java.util.Date") on PetClinic's
// JdbcVisitRowMapperExt, so GET /api/visits answered 500. The source,
// testdata/modelled/sql_date_widening, prints on the JVM what its
// expected.txt holds; the differential module carries no rt/jdbc, so
// the Go is checked as text, and the conversions run in rt/jdbc's own
// tests (TestUtilDateOfSqlTypes).
func TestSqlDateWidensToUtilDate(t *testing.T) {
	work := t.TempDir()
	m := exportCorpus(t, work, []string{"sql_date_widening"})
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	loadTestPack(t, pm)
	res, err := Translate(&Args{Model: m, Packs: pm, Module: testModule, RuntimeOverlay: testOverlay(), Classes: classesOf(m, "cases/sql_date_widening")})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("diagnostic: %s", d.String())
	}
	var src string
	for _, b := range res.Files {
		src += string(b)
	}
	for _, want := range []string{"jdbc.DateToUtil(", "jdbc.TimestampToUtil(", "jdbc.TimeToUtil("} {
		if !strings.Contains(src, want) {
			t.Errorf("the Go lacks %s:\n%s", want, src)
		}
	}
	if strings.Contains(src, `CastTo[*java.Date]`) {
		t.Errorf("a sql date is cast to java.util.Date:\n%s", src)
	}
}
