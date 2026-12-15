// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/kafkarec"
	"github.com/marcelocantos/jago/oracle/internal/model"
)

// clockSamplesEach is how many readings of the database's clock are
// taken at the start of a case and again at its end.
const clockSamplesEach = 5

// clockSample is one reading of the database's clock between two readings
// of the oracle's.
type clockSample struct {
	before, after time.Time
	db            time.Time
}

// clockSamples asks the database for clock_timestamp() n times.
func (d *direct) clockSamples(ctx context.Context, n int) []clockSample {
	var out []clockSample
	for i := 0; i < n; i++ {
		before := time.Now()
		_, rows, err := d.query(ctx, "SELECT clock_timestamp()", nil)
		after := time.Now()
		if err != nil || len(rows) != 1 || len(rows[0]) != 1 {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, strings.TrimPrefix(rows[0][0], "tstz:"))
		if err != nil {
			continue
		}
		out = append(out, clockSample{before: before, after: after, db: t})
	}
	return out
}

// clockOffset estimates the database clock minus the oracle's from the
// sample with the shortest round trip, NTP-style: the reading was taken
// somewhere between before and after, so the offset is known to within
// half the round trip. The uncertainty also covers the spread between the
// best sample at the start and the best at the end (drift during the case).
func clockOffset(samples []clockSample) (offset, uncertainty int64, n int) {
	if len(samples) == 0 {
		return 0, 0, 0
	}
	best := func(ss []clockSample) (int64, int64) {
		var off, unc int64 = 0, -1
		for _, s := range ss {
			rtt := s.after.Sub(s.before).Nanoseconds()
			mid := s.before.Add(time.Duration(rtt / 2))
			if unc < 0 || rtt/2 < unc {
				unc = rtt / 2
				off = s.db.Sub(mid).Nanoseconds()
			}
		}
		return off, unc
	}
	half := len(samples) / 2
	if half == 0 {
		o, u := best(samples)
		return o, u, len(samples)
	}
	o1, u1 := best(samples[:half])
	o2, u2 := best(samples[half:])
	offset = (o1 + o2) / 2
	spread := o1 - o2
	if spread < 0 {
		spread = -spread
	}
	uncertainty = max(u1, u2) + spread/2
	return offset, uncertainty, len(samples)
}

// setDBClock records a measured database offset. No readable sample is
// an error: writing a zero offset would claim a perfect clock (D47).
func setDBClock(c *model.Clock, samples []clockSample) error {
	off, unc, n := clockOffset(samples)
	if n == 0 {
		return fmt.Errorf("database clock: no sample could be read")
	}
	c.DBOffsetNs, c.DBUncertaintyNs, c.DBSamples = off, unc, n
	return nil
}

// offsetWatch polls the broker's end offsets while the service runs, so
// that each record's first sighting bounds the timestamp the producer
// gave it.
type offsetWatch struct {
	mu    sync.Mutex
	polls []offsetPoll
	done  chan struct{}
	once  sync.Once
	wg    sync.WaitGroup
}

type offsetPoll struct {
	at   time.Time
	ends kafkarec.Offsets
}

const offsetWatchEvery = 50 * time.Millisecond

func startOffsetWatch(ctx context.Context, b *kafkarec.Broker) *offsetWatch {
	w := &offsetWatch{done: make(chan struct{})}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		for {
			pctx, cancel := context.WithTimeout(ctx, time.Second)
			ends, err := b.Ends(pctx)
			cancel()
			at := time.Now()
			if err == nil {
				w.mu.Lock()
				w.polls = append(w.polls, offsetPoll{at: at, ends: ends})
				w.mu.Unlock()
			}
			select {
			case <-w.done:
				return
			case <-ctx.Done():
				return
			case <-time.After(offsetWatchEvery):
			}
		}
	}()
	return w
}

func (w *offsetWatch) stop() {
	w.once.Do(func() { close(w.done) })
	w.wg.Wait()
}

// seen is when a poll first showed the record at offset in the log.
func (w *offsetWatch) seen(topic string, partition int32, offset int64) (time.Time, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range w.polls {
		if p.ends[topic][partition] > offset {
			return p.at, true
		}
	}
	return time.Time{}, false
}

// awaitLockWait waits until at least n sessions of the case's database
// are waiting for a lock, bounded by timeouts.holdWait. A fixed pause
// before releasing a held commit races the service on a loaded machine:
// the second request may not yet have reached the lock, and then the
// interleaving the case claims to exercise did not happen.
func (r *caseRun) awaitLockWait(ctx context.Context, n int) bool {
	if r.direct == nil {
		return false
	}
	ctx, stop := context.WithTimeout(ctx, time.Duration(r.e.args.Suite.Timeouts.HoldWait))
	defer stop()
	for ctx.Err() == nil {
		qctx, cancel := context.WithTimeout(ctx, time.Duration(r.e.args.Suite.Timeouts.PeerQuery))
		_, rows, err := r.direct.query(qctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'", nil)
		cancel()
		if err == nil && len(rows) == 1 && len(rows[0]) == 1 {
			var got int
			if _, err := fmt.Sscanf(strings.TrimPrefix(rows[0][0], "int:"), "%d", &got); err == nil && got >= n {
				return true
			}
		}
		waitContext(ctx, 10*time.Millisecond)
	}
	return false
}
