// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
)

// recordedFileNotFound stands in for java.io.FileNotFoundException,
// which this runtime does not otherwise construct. Its superclass is
// IOException, as in the JDK, so a rollbackOn rule for IOException
// matches it.
type recordedFileNotFound struct{ java.IOException }

func (e *recordedFileNotFound) Class_() *java.Class {
	return java.JDKClass("java.io.FileNotFoundException")
}

// TestJakartaTransactionalMatchesSpring runs the runtime's rollback
// rule over what Spring's attribute source recorded for each method of
// Placement.Rules (rt/jdbc/testdata/t29record): the attribute text
// becomes tx.Attributes the way the generated literal states it, and
// every exception recorded as rolling back or not must do the same.
// The generator's side of the same recording is
// internal/build TestTransactionPlacementFollowsSpring.
func TestJakartaTransactionalMatchesSpring(t *testing.T) {
	var rec struct {
		Placement []struct {
			Class       string          `json:"class"`
			Method      string          `json:"method"`
			Attribute   *string         `json:"attribute"`
			Propagation int32           `json:"propagation"`
			Rollback    map[string]bool `json:"rollback"`
		} `json:"placement"`
	}
	data, err := os.ReadFile("../jdbc/testdata/t29record/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	thrown := map[string]java.Throwable{
		"java.lang.RuntimeException":      java.New1((*java.RuntimeException).InitM, "r"),
		"java.lang.IllegalStateException": java.NewIllegalStateException("i"),
		"java.lang.Exception":             java.New1((*java.Exception).InitM, "e"),
		"java.io.IOException":             java.New1((*java.IOException).InitM, "io"),
		"java.io.FileNotFoundException":   java.New1((*recordedFileNotFound).InitM, "fnf"),
		"java.lang.Error":                 java.New1((*java.Error).InitM, "err"),
		"java.lang.OutOfMemoryError":      java.NewOutOfMemoryError("oom"),
	}
	rows := 0
	for _, row := range rec.Placement {
		if row.Class != "Rules" {
			continue
		}
		rows++
		if row.Attribute == nil {
			t.Fatalf("%s has no recorded attribute", row.Method)
		}
		attrs := attributesFromRecording(*row.Attribute)
		if attrs.Propagation != row.Propagation {
			t.Errorf("%s: propagation %d, recording %d (%s)", row.Method, attrs.Propagation, row.Propagation, *row.Attribute)
		}
		for name, want := range row.Rollback {
			ex := thrown[name]
			if ex == nil {
				t.Fatalf("no throwable for %s", name)
			}
			if got := attrs.RollbackOn(ex); got != want {
				t.Errorf("%s %s: rollback %v, Spring %v (%s)", row.Method, name, got, want, *row.Attribute)
			}
		}
	}
	if rows < 10 {
		t.Fatalf("only %d recorded Rules methods", rows)
	}
}

func attributesFromRecording(text string) *Attributes {
	attrs := &Attributes{}
	for _, part := range strings.Split(text, ",") {
		switch {
		case strings.HasPrefix(part, "PROPAGATION_"):
			attrs.Propagation = propagationByName[part]
		case strings.HasPrefix(part, "-"):
			attrs.RollbackFor = append(attrs.RollbackFor, part[1:])
		case strings.HasPrefix(part, "+"):
			attrs.NoRollbackFor = append(attrs.NoRollbackFor, part[1:])
		}
	}
	return attrs
}

var propagationByName = map[string]int32{
	"PROPAGATION_REQUIRED":      PropagationRequired,
	"PROPAGATION_SUPPORTS":      PropagationSupports,
	"PROPAGATION_MANDATORY":     PropagationMandatory,
	"PROPAGATION_REQUIRES_NEW":  PropagationRequiresNew,
	"PROPAGATION_NOT_SUPPORTED": PropagationNotSupported,
	"PROPAGATION_NEVER":         PropagationNever,
	"PROPAGATION_NESTED":        PropagationNested,
}
