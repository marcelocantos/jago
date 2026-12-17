// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package resilience is resilience4j's rate limiter as FACT configures
// it. The library defaults were printed from resilience4j 2.4.0
// (limit 50, refresh 500ns, timeout 5s). FACT's application.yaml sets
// the "default" instance to 15 per 1s with a 3s timeout, and a burst
// of 90 calls on the JVM returned 60 successes. Waiting out a full
// window cannot be replayed deterministically; Reserve is the
// deterministic check, and the timed burst is named as residue.
package resilience

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/rt/java"
)

// Library defaults of RateLimiterConfig.ofDefaults(), resilience4j 2.4.0.
const (
	DefaultLimit   = 50
	DefaultRefresh = 500 * time.Nanosecond
	DefaultTimeout = 5 * time.Second
)

// Config is one rate-limiter instance.
type Config struct {
	Limit   int
	Refresh time.Duration
	Timeout time.Duration
}

// LibraryDefaults is RateLimiterConfig.ofDefaults().
func LibraryDefaults() Config {
	return Config{Limit: DefaultLimit, Refresh: DefaultRefresh, Timeout: DefaultTimeout}
}

// ConfigFor reads resilience4j.ratelimiter.instances.<name>.* from env.
// A missing instance is the library default. A present value this
// parser does not know is refused by name.
func ConfigFor(name string, env map[string]string) (Config, error) {
	prefix := "resilience4j.ratelimiter.instances." + name + "."
	c := LibraryDefaults()
	if v, ok := env[prefix+"limitForPeriod"]; ok {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 1 {
			return Config{}, &UnsupportedConfig{Key: prefix + "limitForPeriod", Value: v}
		}
		c.Limit = n
	}
	if v, ok := env[prefix+"limitRefreshPeriod"]; ok {
		d, err := parseDuration(v)
		if err != nil {
			return Config{}, &UnsupportedConfig{Key: prefix + "limitRefreshPeriod", Value: v}
		}
		c.Refresh = d
	}
	if v, ok := env[prefix+"timeoutDuration"]; ok {
		d, err := parseDuration(v)
		if err != nil {
			return Config{}, &UnsupportedConfig{Key: prefix + "timeoutDuration", Value: v}
		}
		c.Timeout = d
	}
	return c, nil
}

// ConfigFrom is ConfigFor for a getter. A missing key stays at the
// library default, so a caller that forgets the instance name and
// passes nothing gets 50 per 500ns, which TestFactDefaultInstance
// rejects for FACT's "default".
func ConfigFrom(name string, get func(string) (string, bool)) (Config, error) {
	m := map[string]string{}
	if get != nil {
		prefix := "resilience4j.ratelimiter.instances." + name + "."
		for _, k := range []string{"limitForPeriod", "limitRefreshPeriod", "timeoutDuration"} {
			if v, ok := get(prefix + k); ok {
				m[prefix+k] = v
			}
		}
	}
	return ConfigFor(name, m)
}

// RequestNotPermitted is the exception the aspect raises when a call
// is not admitted. The message is RequestNotPermitted.createRequestNotPermitted
// (resilience4j 2.4.0). Boot's error page turns it into the 500 JSON
// the JVM returned; the handler's type is what an include-exception
// body would name.
type RequestNotPermitted struct{ java.RuntimeException }

func (e *RequestNotPermitted) Class_() *java.Class {
	return java.JDKClass("io.github.resilience4j.ratelimiter.RequestNotPermitted")
}

func (e *RequestNotPermitted) As_RequestNotPermitted() *RequestNotPermitted { return e }

// Rejected is that exception for the limiter named name.
func Rejected(name string) *RequestNotPermitted {
	return java.New1((*RequestNotPermitted).InitM, fmt.Sprintf("RateLimiter '%s' does not permit further calls", name))
}

// parseDuration reads the suffixes the FACT config and the library
// default use: ns, us, ms, s, m, h, with an integer count.
func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	units := []struct {
		suf string
		d   time.Duration
	}{
		{"ns", time.Nanosecond},
		{"us", time.Microsecond},
		{"ms", time.Millisecond},
		{"s", time.Second},
		{"m", time.Minute},
		{"h", time.Hour},
	}
	for _, u := range units {
		if n, ok := strings.CutSuffix(s, u.suf); ok {
			i, err := strconv.Atoi(n)
			if err != nil || i < 0 {
				return 0, errBad
			}
			return time.Duration(i) * u.d, nil
		}
	}
	return 0, errBad
}

var errBad = &UnsupportedConfig{Key: "duration"}

// UnsupportedConfig names a resilience4j setting this pack does not implement.
type UnsupportedConfig struct{ Key, Value string }

func (e *UnsupportedConfig) Error() string {
	return e.Key + "=" + e.Value + " is not implemented"
}

// Limiter is one named limiter. Reserve reports how long a call that
// arrives at `now` must wait. A wait longer than the timeout does not
// take a permit. The 90-wide burst recorded on the JVM (60 allowed,
// 30 refused, about 3s) is what Reserve returns for a shared instant;
// sleeping that long is oracle residue.
type Limiter struct {
	cfg    Config
	mu     sync.Mutex
	origin time.Time
	next   int64
	now    func() time.Time
	sleep  func(time.Duration)
}

// NewLimiter builds a limiter. The clock and the sleep are the real
// ones; tests replace them through Limiter fields only by NewLimiterAt.
func NewLimiter(cfg Config) *Limiter {
	return &Limiter{cfg: cfg, now: time.Now, sleep: time.Sleep}
}

// NewLimiterAt is NewLimiter with a clock. sleep may be nil, in which
// case Acquire waits by calling the real sleep.
func NewLimiterAt(cfg Config, now func() time.Time, sleep func(time.Duration)) *Limiter {
	if now == nil {
		now = time.Now
	}
	if sleep == nil {
		sleep = time.Sleep
	}
	return &Limiter{cfg: cfg, now: now, sleep: sleep}
}

// Config is the configuration this limiter was built with.
func (l *Limiter) Config() Config { return l.cfg }

// Reserve is the permit decision at a fixed instant, without sleeping.
// ok is false when the wait would exceed the timeout; the permit is
// not consumed. A wait equal to the timeout is allowed (the recorded
// burst grants the cycle that starts at exactly 3s).
func (l *Limiter) Reserve(now time.Time) (wait time.Duration, ok bool) {
	if l.cfg.Limit < 1 || l.cfg.Refresh <= 0 {
		return 0, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.origin.IsZero() {
		l.origin = now
	}
	elapsed := now.Sub(l.origin)
	if elapsed < 0 {
		elapsed = 0
	}
	cycle := int64(elapsed / l.cfg.Refresh)
	start := cycle * int64(l.cfg.Limit)
	if l.next < start {
		l.next = start
	}
	slot := l.next
	slotCycle := slot / int64(l.cfg.Limit)
	ready := l.origin.Add(time.Duration(slotCycle) * l.cfg.Refresh)
	w := ready.Sub(now)
	if w < 0 {
		w = 0
	}
	if w > l.cfg.Timeout {
		return w, false
	}
	l.next = slot + 1
	return w, true
}

// Acquire waits for a permit. It returns false when the wait would
// exceed the timeout.
func (l *Limiter) Acquire() bool {
	w, ok := l.Reserve(l.now())
	if !ok {
		return false
	}
	if w > 0 {
		l.sleep(w)
	}
	return true
}

// Run calls fn once a permit is available. A refused call returns
// ErrRejected and does not call fn.
func (l *Limiter) Run(fn func() any) (any, error) {
	if !l.Acquire() {
		return nil, ErrRejected
	}
	return fn(), nil
}

// ErrRejected is a call the limiter did not admit.
var ErrRejected = &rejected{}

type rejected struct{}

func (e *rejected) Error() string { return "rate limit exceeded" }
