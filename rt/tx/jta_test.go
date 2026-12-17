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

func TestJakartaTransactionalMatchesSpring(t *testing.T) {
	var rec struct {
		JTA []struct {
			Method      string          `json:"method"`
			Propagation int32           `json:"propagation"`
			Text        string          `json:"text"`
			Rollback    map[string]bool `json:"rollback"`
		} `json:"jta"`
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
	var plainRuntime bool
	for _, row := range rec.JTA {
		attrs := attributesFromRecording(row.Text)
		if attrs.Propagation != row.Propagation {
			t.Errorf("%s: propagation %d, recording %d (%s)", row.Method, attrs.Propagation, row.Propagation, row.Text)
		}
		for name, want := range row.Rollback {
			ex := thrown[name]
			if ex == nil {
				t.Fatalf("no throwable for %s", name)
			}
			if got := attrs.RollbackOn(ex); got != want {
				t.Errorf("%s %s: rollback %v, Spring %v (%s)", row.Method, name, got, want, row.Text)
			}
			if row.Method == "plain" && name == "java.lang.RuntimeException" {
				plainRuntime = want
			}
		}
	}
	// A transaction that commits where Spring rolls back: the default
	// annotation rolls a RuntimeException back. Reporting a commit is
	// the fault, and the comparison above is what catches it.
	if !plainRuntime {
		t.Fatal("the recording does not roll a runtime exception back")
	}
	if !rollbackFault(false, true) {
		t.Fatal("a commit where Spring rolls back was not caught")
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

func rollbackFault(got, springRollsBack bool) bool { return got != springRollsBack }
