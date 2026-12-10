// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"context"
	"math/rand/v2"
	"time"
)

// The life of a pool's connections, ported from HikariCP 6.3.3 and
// 7.1.0 (com.zaxxer.hikari.pool.HikariPool: checkFailFast, fillPool,
// PoolEntryCreator, HouseKeeper, createPoolEntry's MaxLifetimeTask and
// KeepaliveTask, softEvictConnection, closeConnection; the two versions
// agree on all of it). What a Java service can observe of it, and the
// pack reproduces:
//
//   - When the pool starts (the first getConnection) it opens one
//     connection, which reads the server's default isolation level; with
//     minimumIdle above zero that connection stays in the pool,
//     otherwise it is closed again and the borrower gets a second one.
//   - A housekeeper runs 100 ms after the start and then every 30
//     seconds. It closes connections idle for longer than idleTimeout
//     (only when minimumIdle is below maximumPoolSize, never below
//     minimumIdle idle connections), then fills the pool in the
//     background to minimumIdle idle connections, one at a time with a
//     30 ms pause after each, never above maximumPoolSize. By default
//     minimumIdle is maximumPoolSize, so the pool fills to its size.
//   - Each connection retires at maxLifetime less a random variance of
//     up to a quarter (when maxLifetime is above 10 seconds; 30 minutes
//     by default): idle, it is closed then; in use, when it comes back.
//   - Each connection is checked every keepaliveTime less a random
//     variance of up to a fifth (2 minutes by default) while it is
//     idle: one that fails its check (pgjdbc's isValid) is closed.
//   - Closing a connection fills the pool again.
//
// The timing is HikariCP's, measured from the same events, but the
// random variances are drawn independently: a Go pool and a Java pool
// started together do not retire or check the same connection at the
// same instant (rt/jdbc/README.md, "Limits").

// housekeepingPeriod is HikariCP's housekeeping period
// (com.zaxxer.hikari.housekeeping.periodMs).
const housekeepingPeriod = 30 * time.Second

// housekeepingDelay is the housekeeper's first delay.
const housekeepingDelay = 100 * time.Millisecond

// addPause is PoolEntryCreator's pause after adding a connection.
const addPause = 30 * time.Millisecond

// HikariDefaults are HikariConfig's defaults for the lifetime settings.
const (
	DefaultIdleTimeout   = 10 * time.Minute
	DefaultMaxLifetime   = 30 * time.Minute
	DefaultKeepaliveTime = 2 * time.Minute
)

// ValidateNumerics is HikariConfig.validateNumerics for the lifetime
// settings: the values HikariCP actually uses. minIdle < 0 means unset.
func ValidateNumerics(maxSize, minIdle int, idleTimeout, maxLifetime, keepalive time.Duration) (int, time.Duration, time.Duration, time.Duration) {
	if maxLifetime != 0 && maxLifetime < 30*time.Second {
		maxLifetime = DefaultMaxLifetime
	}
	if keepalive != 0 && keepalive < 30*time.Second {
		keepalive = 0
	}
	if keepalive != 0 && maxLifetime != 0 && keepalive >= maxLifetime {
		keepalive = 0
	}
	if minIdle < 0 || minIdle > maxSize {
		minIdle = maxSize
	}
	if idleTimeout+time.Second > maxLifetime && maxLifetime > 0 && minIdle < maxSize {
		idleTimeout = 0
	} else if idleTimeout != 0 && idleTimeout < 10*time.Second && minIdle < maxSize {
		idleTimeout = DefaultIdleTimeout
	}
	return minIdle, idleTimeout, maxLifetime, keepalive
}

// start is the construction of a HikariPool on the first
// getConnection: checkFailFast, then the housekeeper. Until it succeeds
// every getConnection tries again, as HikariDataSource does.
func (p *Pool) start(ctx context.Context) *SQLError {
	p.mu.Lock()
	for !p.started && p.starting != nil {
		wait := p.starting
		p.mu.Unlock()
		<-wait
		p.mu.Lock()
	}
	if p.started || p.closed {
		p.mu.Unlock()
		return nil
	}
	p.starting = make(chan struct{})
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		close(p.starting)
		p.starting = nil
		p.mu.Unlock()
	}()

	if p.cfg.InitializationFailTimeout >= 0 {
		conn, err := p.open(ctx, true)
		if err != nil {
			p.mu.Lock()
			p.lastFailure = err
			p.mu.Unlock()
			if p.cfg.InitializationFailTimeout > 0 {
				// A PoolInitializationException, which
				// HikariDataSource.getConnection unwraps to the
				// connection's SQLException (fixture
				// jdbc/r3-config-keys).
				return err
			}
		} else if p.cfg.MinIdle > 0 {
			p.mu.Lock()
			e := &entry{conn: conn, state: entryNotInUse, lastAccessed: time.Now()}
			p.shared = append(p.shared, e)
			p.scheduleTasks(e)
			p.mu.Unlock()
		} else {
			// "initialization check complete and minimumIdle is zero"
			conn.Close()
		}
	}
	p.mu.Lock()
	p.started = true
	stop := make(chan struct{})
	p.housekeeping = stop
	p.mu.Unlock()
	go p.houseKeeper(stop)
	return nil
}

// houseKeeper is HikariPool.HouseKeeper on its fixed delay.
func (p *Pool) houseKeeper(stop chan struct{}) {
	timer := time.NewTimer(housekeepingDelay)
	defer timer.Stop()
	for {
		select {
		case <-stop:
			return
		case <-timer.C:
		}
		p.houseKeep()
		timer.Reset(housekeepingPeriod)
	}
}

func (p *Pool) houseKeep() {
	if p.cfg.IdleTimeout > 0 && p.cfg.MinIdle < p.cfg.MaxSize {
		p.mu.Lock()
		var notInUse []*entry
		for _, e := range p.shared {
			if e.state == entryNotInUse {
				notInUse = append(notInUse, e)
			}
		}
		maxToRemove := len(notInUse) - p.cfg.MinIdle
		var retire []*entry
		now := time.Now()
		for _, e := range notInUse {
			if maxToRemove > 0 && now.Sub(e.lastAccessed) > p.cfg.IdleTimeout && e.state == entryNotInUse {
				e.state = entryReserved
				retire = append(retire, e)
				maxToRemove--
			}
		}
		p.mu.Unlock()
		for _, e := range retire {
			p.remove(e, nil)
		}
	}
	p.fillPool()
}

// fillPool queues PoolEntryCreator tasks for the idle connections
// short of minimumIdle.
func (p *Pool) fillPool() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	_, _, idle, _ := p.counts()
	if len(p.shared)+p.opening < p.cfg.MaxSize && idle < p.cfg.MinIdle {
		p.queueAdds(p.cfg.MinIdle - idle)
	}
}

// addBagItem is HikariPool.addBagItem: one more creator when threads
// are waiting for a connection than creators are queued.
func (p *Pool) addBagItem() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.waiters) > p.pendingAdds {
		p.queueAdds(1)
	}
}

// queueAdds queues creators for the single connection-adder thread
// (its queue holds at most maximumPoolSize tasks). p.mu is held.
func (p *Pool) queueAdds(n int) {
	p.pendingAdds = min(p.pendingAdds+n, p.cfg.MaxSize)
	if !p.adderRunning && p.pendingAdds > 0 {
		p.adderRunning = true
		go p.adder()
	}
}

// adder is the connection-adder executor running PoolEntryCreator
// tasks one after another.
func (p *Pool) adder() {
	for {
		p.mu.Lock()
		if p.pendingAdds == 0 || p.closed {
			p.pendingAdds = 0
			p.adderRunning = false
			p.mu.Unlock()
			return
		}
		p.pendingAdds--
		p.mu.Unlock()
		p.createOne()
	}
}

// shouldContinueCreating is PoolEntryCreator's: below the pool's size,
// and short of minimumIdle idle connections or with more waiters than
// idle connections. p.mu is held.
func (p *Pool) shouldContinueCreating() bool {
	if p.closed || !p.started {
		return false
	}
	_, _, idle, waiting := p.counts()
	return len(p.shared)+p.opening < p.cfg.MaxSize && (idle < p.cfg.MinIdle || waiting > idle)
}

// createOne is PoolEntryCreator.call: add one connection, retrying with
// a growing pause while it is still needed.
func (p *Pool) createOne() {
	backoff := 10 * time.Millisecond
	for {
		p.mu.Lock()
		if !p.shouldContinueCreating() {
			p.mu.Unlock()
			return
		}
		p.opening++
		first := !p.initialised
		p.mu.Unlock()
		conn, err := p.open(context.Background(), first)
		p.mu.Lock()
		p.opening--
		if err == nil {
			e := &entry{conn: conn, state: entryNotInUse, lastAccessed: time.Now()}
			if p.closed {
				p.mu.Unlock()
				conn.Close()
				return
			}
			p.shared = append(p.shared, e)
			p.scheduleTasks(e)
			// ConcurrentBag.add: a waiting borrower takes it at once.
			if len(p.waiters) > 0 {
				ch := p.waiters[0]
				p.waiters = p.waiters[1:]
				e.state = entryInUse
				ch <- e
			}
			p.mu.Unlock()
			time.Sleep(addPause)
			return
		}
		p.lastFailure = err
		p.mu.Unlock()
		time.Sleep(backoff)
		backoff = min(5*time.Second, backoff*2)
	}
}

// scheduleTasks is createPoolEntry's scheduling of the entry's end of
// life and keepalive. p.mu is held.
func (p *Pool) scheduleTasks(e *entry) {
	if life := p.cfg.MaxLifetime; life > 0 {
		if life > 10*time.Second {
			life -= time.Duration(rand.Int64N(int64(life / 4)))
		}
		e.endOfLife = time.AfterFunc(life, func() { p.endOfLife(e) })
	}
	if keep := p.cfg.KeepaliveTime; keep > 0 {
		heartbeat := keep - time.Duration(rand.Int64N(int64(keep/5)))
		var tick func()
		tick = func() {
			if p.keepalive(e) {
				p.mu.Lock()
				if e.state != entryRemoved && !p.closed {
					e.keepalive = time.AfterFunc(heartbeat, tick)
				}
				p.mu.Unlock()
			}
		}
		e.keepalive = time.AfterFunc(heartbeat, tick)
	}
}

// stopTasks cancels the entry's scheduled tasks. p.mu is held.
func (e *entry) stopTasks() {
	if e.endOfLife != nil {
		e.endOfLife.Stop()
	}
	if e.keepalive != nil {
		e.keepalive.Stop()
	}
}

// endOfLife is MaxLifetimeTask: soft eviction, then a creator if
// threads are waiting.
func (p *Pool) endOfLife(e *entry) {
	p.mu.Lock()
	if e.state == entryRemoved || p.closed {
		p.mu.Unlock()
		return
	}
	e.evicted = true
	reserved := e.state == entryNotInUse
	if reserved {
		e.state = entryReserved
	}
	p.mu.Unlock()
	if reserved {
		p.remove(e, nil)
		p.addBagItem()
	}
}

// keepalive is KeepaliveTask: an idle connection is taken aside and
// checked; a dead one is closed. It reports whether the task should run
// again.
func (p *Pool) keepalive(e *entry) bool {
	p.mu.Lock()
	if e.state == entryRemoved || p.closed {
		p.mu.Unlock()
		return false
	}
	if e.state != entryNotInUse {
		p.mu.Unlock()
		return true
	}
	e.state = entryReserved
	p.mu.Unlock()
	if !p.alive(context.Background(), e.conn) {
		p.mu.Lock()
		e.evicted = true
		p.mu.Unlock()
		p.remove(e, nil)
		p.addBagItem()
		return false
	}
	p.mu.Lock()
	if e.state == entryReserved {
		// ConcurrentBag.unreserve: back to idle, or to a waiter.
		if len(p.waiters) > 0 {
			ch := p.waiters[0]
			p.waiters = p.waiters[1:]
			e.state = entryInUse
			ch <- e
		} else {
			e.state = entryNotInUse
		}
	}
	p.mu.Unlock()
	return true
}
