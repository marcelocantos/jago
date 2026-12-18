// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package kafka_test

import (
	"os"
	"reflect"
	"testing"

	"github.com/marcelocantos/jago/rt/kafka/kafkatest"
)

// The fixture jar (testdata/listener) is named by JAGO_KAFKA_FIXTURE_JAR;
// the tests skip without it, as the Temporal tests skip without their
// class path. `cv -d kafka-test` builds it and sets the variable.
const jarVar = "JAGO_KAFKA_FIXTURE_JAR"

func fixtureJar(t *testing.T) string {
	t.Helper()
	jar := os.Getenv(jarVar)
	if jar == "" {
		t.Skipf("set %s to the built fixture (gradle --offline -p rt/kafka/testdata/listener bootJar)", jarVar)
	}
	if _, err := os.Stat(jar); err != nil {
		t.Fatalf("%s: %v", jarVar, err)
	}
	return jar
}

func compare(t *testing.T, ref, cand kafkatest.Outcome) {
	t.Helper()
	if !reflect.DeepEqual(ref, cand) {
		t.Errorf("outcomes differ\nJVM:\n%sGo:\n%s", ref, cand)
	}
}
