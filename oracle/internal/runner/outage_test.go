// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

func caseNamed(name string) *suite.Case { return &suite.Case{Name: name} }

func shortOutage() outageTiming {
	return outageTiming{floor: 50 * time.Millisecond, multiple: 4, quietCap: 200 * time.Millisecond, slack: 30 * time.Millisecond, poll: 10 * time.Millisecond}
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func (c *fakeClock) wait(_ context.Context, d time.Duration) { c.t = c.t.Add(d) }

func (c *fakeClock) as() outageClock {
	return outageClock{now: c.now, wait: c.wait}
}

// scriptRefusals makes one refusal per `every` from origin until stopAt,
// then freezes. stopAt zero means it never stops.
type scriptRefusals struct {
	clock  *fakeClock
	origin time.Time
	every  time.Duration
	stopAt time.Time
}

func (s *scriptRefusals) Refusals() (int, time.Time, time.Duration) {
	end := s.clock.t
	if !s.stopAt.IsZero() && end.After(s.stopAt) {
		end = s.stopAt
	}
	if end.Before(s.origin) {
		return 0, time.Time{}, 0
	}
	n := int(end.Sub(s.origin)/s.every) + 1
	last := s.origin.Add(time.Duration(n-1) * s.every)
	return n, last, s.every
}

func TestProducerGaveUpScalesWithTheRetriesItSaw(t *testing.T) {
	t0 := time.Unix(0, 0)
	timing := outageTiming{floor: 10 * time.Second, multiple: 4, quietCap: 45 * time.Second}
	if producerGaveUp(3, t0, time.Second, t0.Add(9*time.Second), timing) {
		t.Fatal("a 9s gap is inside the 10s floor")
	}
	if !producerGaveUp(3, t0, time.Second, t0.Add(10*time.Second), timing) {
		t.Fatal("a 10s gap with fast retries is the producer having stopped")
	}
	// The longest retry already seen was 8s, so 32s of silence is the bar.
	if producerGaveUp(3, t0, 8*time.Second, t0.Add(31*time.Second), timing) {
		t.Fatal("silence shorter than four times the slowest retry is still a retry")
	}
	if !producerGaveUp(3, t0, 8*time.Second, t0.Add(32*time.Second), timing) {
		t.Fatal("four times the slowest retry, and the producer has stopped")
	}
	// A single long stall must not push the quiet wait without a bound.
	if !producerGaveUp(3, t0, 20*time.Second, t0.Add(45*time.Second), timing) {
		t.Fatal("the quiet wait is capped")
	}
	if producerGaveUp(0, t0, 0, t0.Add(time.Minute), timing) {
		t.Fatal("no connection attempt is not a give-up")
	}
}

func TestWaitEndsWhenAttemptsStop(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1_000, 0)}
	answered := clock.t
	src := &scriptRefusals{clock: clock, origin: answered, every: 10 * time.Millisecond, stopAt: answered.Add(40 * time.Millisecond)}
	held, capped, err := waitProducerQuiet(context.Background(), src, answered, answered, 0, false, time.Second, shortOutage(), clock.as())
	if err != nil {
		t.Fatal(err)
	}
	if capped {
		t.Fatal("the producer stopped; the wait must not be reported as a cap")
	}
	// Stop at 40ms, then the 50ms floor. The poll steps by 10ms.
	if held < 90*time.Millisecond || held > 120*time.Millisecond {
		t.Fatalf("held %s, want about 90ms of attempts plus the quiet floor, not a fixed long wait", held)
	}
}

func TestWaitCapsAProducerThatKeepsConnecting(t *testing.T) {
	clock := &fakeClock{t: time.Unix(2_000, 0)}
	answered := clock.t
	src := &scriptRefusals{clock: clock, origin: answered, every: 10 * time.Millisecond}
	held, capped, err := waitProducerQuiet(context.Background(), src, answered, answered, 100*time.Millisecond, true, time.Second, shortOutage(), clock.as())
	if err != nil {
		t.Fatal(err)
	}
	if !capped {
		t.Fatal("a producer that keeps connecting must be cut at the reference hold plus slack")
	}
	want := 130 * time.Millisecond // 100ms reference hold + 30ms slack
	if held < want || held > want+shortOutage().poll {
		t.Fatalf("held %s, want %s", held, want)
	}
}

func TestWaitWithoutAGiveUpIsAnError(t *testing.T) {
	clock := &fakeClock{t: time.Unix(3_000, 0)}
	answered := clock.t
	src := &scriptRefusals{clock: clock, origin: answered, every: 10 * time.Millisecond}
	_, capped, err := waitProducerQuiet(context.Background(), src, answered, answered, 0, false, 80*time.Millisecond, shortOutage(), clock.as())
	if err == nil {
		t.Fatal("a reference run whose producer never stops must be an error, not a pass")
	}
	if capped {
		t.Fatal("a measuring run has no cap")
	}
	if !strings.Contains(err.Error(), "still sending produce requests") {
		t.Fatal(err)
	}
}

func TestWaitWithNoAttemptIsAnError(t *testing.T) {
	clock := &fakeClock{t: time.Unix(4_000, 0)}
	answered := clock.t
	_, _, err := waitProducerQuiet(context.Background(), zeroRefusals{}, answered, answered, 0, false, 30*time.Millisecond, shortOutage(), clock.as())
	if err == nil || !strings.Contains(err.Error(), "no produce attempt") {
		t.Fatalf("missing attempts must be an error: %v", err)
	}
}

type zeroRefusals struct{}

func (zeroRefusals) Refusals() (int, time.Time, time.Duration) { return 0, time.Time{}, 0 }

func TestReplayWithoutAMeasuredHoldIsAnError(t *testing.T) {
	r := &caseRun{e: &env{args: &Args{
		Reference: map[string]*model.Case{"broker-down": {}},
	}}, c: caseNamed("broker-down")}
	_, _, err := r.referenceBrokerHold(0)
	if err == nil || !strings.Contains(err.Error(), "no measured producer give-up") {
		t.Fatalf("a replay must not invent a wait: %v", err)
	}
}

func TestCappedHoldIsNotAMeasurement(t *testing.T) {
	r := &caseRun{e: &env{args: &Args{
		Reference: map[string]*model.Case{"broker-down": {BrokerHolds: []model.BrokerHold{{Step: 0, Ms: 1000, Capped: true}}}},
	}}, c: caseNamed("broker-down")}
	_, _, err := r.referenceBrokerHold(0)
	if err == nil || !strings.Contains(err.Error(), "stopped at a cap") {
		t.Fatalf("a capped hold is not a measurement of the producer: %v", err)
	}
}

func TestMeasuredHoldIsTheCap(t *testing.T) {
	r := &caseRun{e: &env{args: &Args{
		Reference: map[string]*model.Case{"broker-down": {BrokerHolds: []model.BrokerHold{{Step: 0, Ms: 125_000}}}},
	}}, c: caseNamed("broker-down")}
	hold, hasRef, err := r.referenceBrokerHold(0)
	if err != nil || !hasRef || hold != 125*time.Second {
		t.Fatalf("hold %s hasRef %v err %v", hold, hasRef, err)
	}
}

func TestMeasuringRunHasNoCap(t *testing.T) {
	r := &caseRun{e: &env{args: &Args{CheckExpect: true}}, c: caseNamed("broker-down")}
	hold, hasRef, err := r.referenceBrokerHold(0)
	if err != nil || hasRef || hold != 0 {
		t.Fatalf("a reference run measures; it does not cap: %s %v %v", hold, hasRef, err)
	}
}
