// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"context"
	"fmt"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/suite"
)

// A broker outage used to sleep for a fixed downAfter (180s on the
// ledger) after the answer. The producer's own delivery timeout is what
// has to elapse; the rest was margin. The forwarder counts Kafka Produce
// requests it refuses. Metadata refresh keeps connecting after a record
// expires, so the outage ends when Produce requests stop (D47).

const (
	// brokerQuietFloor is the shortest silence treated as the producer
	// having given up. Kafka's reconnect backoff tops out at one second
	// by default, so a gap of several times that is not a retry in progress.
	brokerQuietFloor = 10 * time.Second
	// brokerQuietMultiple scales the silence with the slowest retry this
	// outage has already shown, so a producer retrying slowly under load
	// is not told it has stopped.
	brokerQuietMultiple = 4
	// brokerQuietCap bounds that scaled silence. A single long stall
	// must not make the next give-up wait for several minutes.
	brokerQuietCap = 45 * time.Second
	// brokerHoldSlack is how much longer a replay may keep the broker
	// down than the reference measured. The reference's give-up is
	// anchored at its send; a candidate whose answer came sooner after
	// the send still has the record in flight for about that difference.
	brokerHoldSlack = 45 * time.Second
	brokerPoll      = 200 * time.Millisecond
	// brokerMinAttempts is how many refused Produce requests count as the
	// producer having been in its retry loop. One reconnect when the
	// outage starts, before the send, is not that loop.
	brokerMinAttempts = 8
)

// refusalSource is the broker forwarder, or a stand-in in tests.
type refusalSource interface {
	Refusals() (n int, last time.Time, maxGap time.Duration)
}

type outageTiming struct {
	floor    time.Duration
	multiple int
	quietCap time.Duration
	slack    time.Duration
	poll     time.Duration
}

func realOutage() outageTiming {
	return outageTiming{
		floor: brokerQuietFloor, multiple: brokerQuietMultiple,
		quietCap: brokerQuietCap, slack: brokerHoldSlack, poll: brokerPoll,
	}
}

type outageClock struct {
	now  func() time.Time
	wait func(ctx context.Context, d time.Duration)
}

func realClock() outageClock {
	return outageClock{now: time.Now, wait: waitContext}
}

// producerGaveUp reports whether the latest refusal is old enough that
// the producer has stopped connecting, rather than waiting out its backoff.
func producerGaveUp(n int, last time.Time, maxGap time.Duration, now time.Time, t outageTiming) bool {
	if n == 0 || last.IsZero() {
		return false
	}
	need := t.floor
	if scaled := time.Duration(t.multiple) * maxGap; scaled > need {
		need = scaled
	}
	if t.quietCap > 0 && need > t.quietCap {
		need = t.quietCap
	}
	return !now.Before(last.Add(need))
}

// waitProducerQuiet blocks until Produce requests stop, or until
// the reference's measured hold plus slack, whichever is sooner.
// notBefore keeps a downFor minimum. hasRef is false on a reference or
// control run: there is no cap, and reaching ceiling is an error because
// the outage's effect was never observed. held is measured from answered.
func waitProducerQuiet(ctx context.Context, src refusalSource, answered, notBefore time.Time, refHold time.Duration, hasRef bool, ceiling time.Duration, t outageTiming, clock outageClock) (held time.Duration, capped bool, err error) {
	if ceiling <= 0 {
		return 0, false, fmt.Errorf("broker outage: no requestTimeout to bound a producer that never stops sending")
	}
	var capAt time.Time
	if hasRef {
		capAt = answered.Add(refHold + t.slack)
	}
	limit := answered.Add(ceiling)
	// Attempts from before the answer include the connection the outage
	// itself closed. A give-up is either new attempts that then stop, or
	// a retry loop that had already stopped before the answer.
	baseN, _, _ := src.Refusals()
	for {
		if err := ctx.Err(); err != nil {
			return clock.now().Sub(answered), false, err
		}
		now := clock.now()
		n, last, gap := src.Refusals()
		gaveUp := producerGaveUp(n, last, gap, now, t)
		stoppedAfter := n > baseN && gaveUp
		alreadyStopped := baseN >= brokerMinAttempts && !last.IsZero() && !last.After(answered) && gaveUp
		quiet := stoppedAfter || alreadyStopped
		pastFloor := !notBefore.After(now)
		if hasRef && !now.Before(capAt) {
			return now.Sub(answered), true, nil
		}
		if quiet && pastFloor {
			return now.Sub(answered), false, nil
		}
		if !now.Before(limit) {
			if n == 0 {
				return now.Sub(answered), false, fmt.Errorf("broker outage: the producer made no produce attempt during %s after the answer; the outage's effect is unknown", ceiling)
			}
			return now.Sub(answered), false, fmt.Errorf("broker outage: the producer was still sending produce requests %s after the answer (requestTimeout); the outage's effect is unknown", ceiling)
		}
		step := t.poll
		if step <= 0 {
			step = time.Millisecond
		}
		clock.wait(ctx, step)
	}
}

// referenceBrokerHold is the reference run's measured give-up for this
// step. A measuring run (CheckExpect) has none. A replay without one is
// an error: the oracle does not fall back to a fixed wait (D47).
func (r *caseRun) referenceBrokerHold(step int) (hold time.Duration, hasRef bool, err error) {
	if r.e.args.CheckExpect {
		return 0, false, nil
	}
	if r.e.args.Reference == nil {
		return 0, false, fmt.Errorf("broker outage: a replay has no reference recording, so the producer's give-up was not measured")
	}
	ref := r.e.args.Reference[r.c.Name]
	if ref == nil {
		return 0, false, fmt.Errorf("broker outage: the reference has no recording of case %s", r.c.Name)
	}
	for _, h := range ref.BrokerHolds {
		if h.Step != step {
			continue
		}
		if h.Capped {
			return 0, false, fmt.Errorf("broker outage: the reference for step %d stopped at a cap, so it did not measure the producer's give-up; record it again", step)
		}
		return time.Duration(h.Ms) * time.Millisecond, true, nil
	}
	return 0, false, fmt.Errorf("broker outage: the reference recording has no measured producer give-up for step %d; record it again", step)
}

// endBrokerOutage waits out one broker outage and records how long the
// broker stayed down after the answer. downAfter, when set, is the old
// fixed window. Otherwise the outage ends when Produce requests stop (D47).
func (r *caseRun) endBrokerOutage(ctx context.Context, step int, answered, downUntil time.Time, f *suite.Fail) error {
	if f.DownAfter > 0 {
		waitContext(ctx, time.Until(outageEnd(downUntil, f)))
		held := time.Since(answered)
		r.noteBrokerHold(step, held, false)
		r.e.logf("broker outage step %d: fixed window %s", step, held.Round(time.Millisecond))
		return nil
	}
	hold, hasRef, err := r.referenceBrokerHold(step)
	if err != nil {
		return err
	}
	ceiling := time.Duration(r.e.args.Suite.RequestTimeout)
	held, capped, err := waitProducerQuiet(ctx, r.e.kfwd, answered, downUntil, hold, hasRef, ceiling, realOutage(), realClock())
	n, _, gap := r.e.kfwd.Refusals()
	r.noteBrokerHold(step, held, capped)
	how := "producer stopped sending"
	if err != nil {
		how = "no give-up observed"
	} else if capped {
		how = "capped at the reference give-up"
	}
	r.e.logf("broker outage step %d: %s after %s (%d produce attempts, %d other connections, longest produce gap %s)",
		step, how, held.Round(time.Millisecond), n, r.e.kfwd.OtherRefusals(), gap.Round(time.Millisecond))
	return err
}

func (r *caseRun) noteBrokerHold(step int, held time.Duration, capped bool) {
	if held < 0 {
		held = 0
	}
	ms := held.Milliseconds()
	if held > 0 && ms == 0 {
		ms = 1
	}
	r.mu.Lock()
	r.rec.BrokerHolds = append(r.rec.BrokerHolds, model.BrokerHold{Step: step, Ms: ms, Capped: capped})
	r.mu.Unlock()
}
