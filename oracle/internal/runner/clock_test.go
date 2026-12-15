// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"testing"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
)

func TestNoClockSampleIsAnError(t *testing.T) {
	var c model.Clock
	if err := setDBClock(&c, nil); err == nil {
		t.Fatal("no sample sealed as a measured offset")
	}
	if c.DBSamples != 0 || c.DBOffsetNs != 0 || c.DBUncertaintyNs != 0 {
		t.Fatalf("a failed measurement wrote a clock: %+v", c)
	}
	now := time.Now()
	samples := []clockSample{{before: now, after: now.Add(time.Millisecond), db: now.Add(5 * time.Millisecond)}}
	if err := setDBClock(&c, samples); err != nil || c.DBSamples != 1 {
		t.Fatalf("one sample should be a measurement: %v %+v", err, c)
	}
}
