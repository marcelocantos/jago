// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package resilience

import (
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/java"
)

func TestConfigFromMissingStaysAtLibraryDefault(t *testing.T) {
	got, err := ConfigFrom("default", func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	if got.Limit != 50 || got.Refresh != 500*time.Nanosecond || got.Timeout != 5*time.Second {
		t.Fatalf("a getter that finds nothing used %+v; library default is 50 / 500ns / 5s", got)
	}
	got, err = ConfigFrom("default", func(k string) (string, bool) {
		if k == "resilience4j.ratelimiter.instances.default.limitForPeriod" {
			return "15", true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Limit != 15 || got.Refresh != 500*time.Nanosecond || got.Timeout != 5*time.Second {
		t.Fatalf("an unread refresh or timeout was changed: %+v", got)
	}
}

func TestRejectedMessage(t *testing.T) {
	ex := Rejected("default")
	var th java.Throwable = ex
	if th.GetMessage() != "RateLimiter 'default' does not permit further calls" {
		t.Fatalf("message %q", th.GetMessage())
	}
	if ex.Class_().GetName() != "io.github.resilience4j.ratelimiter.RequestNotPermitted" {
		t.Fatalf("class %s", ex.Class_().GetName())
	}
}

func TestLibraryDefaultsRecorded(t *testing.T) {
	d := LibraryDefaults()
	if d.Limit != 50 || d.Refresh != 500*time.Nanosecond || d.Timeout != 5*time.Second {
		t.Fatalf("defaults %+v, resilience4j 2.4.0 printed 50, 500ns, 5s", d)
	}
}

// The seeded fault for a flipped rate-limit default: FACT's instance
// "default" is 15 per 1s with a 3s timeout, not the library's 50.
func TestFactDefaultInstance(t *testing.T) {
	env := map[string]string{
		"resilience4j.ratelimiter.instances.default.limitForPeriod":     "15",
		"resilience4j.ratelimiter.instances.default.limitRefreshPeriod": "1s",
		"resilience4j.ratelimiter.instances.default.timeoutDuration":    "3s",
	}
	got, err := ConfigFor("default", env)
	if err != nil {
		t.Fatal(err)
	}
	if got.Limit != 15 || got.Refresh != time.Second || got.Timeout != 3*time.Second {
		t.Fatalf("FACT config %+v", got)
	}
	missing, err := ConfigFor("default", nil)
	if err != nil {
		t.Fatal(err)
	}
	if missing.Limit != 50 {
		t.Fatalf("a missing instance used %d, library default is 50", missing.Limit)
	}
	if _, err := ConfigFor("default", map[string]string{
		"resilience4j.ratelimiter.instances.default.limitRefreshPeriod": "1 second",
	}); err == nil {
		t.Fatal("an unmodelled duration was accepted")
	}
}

// A burst at one instant. The JVM, with 90 concurrent GET /, returned
// 60 successes and 30 failures at about 3s. That count is 4 cycles of
// 15 (the cycle that starts at exactly the 3s timeout is admitted).
// Sleeping is not part of this check.
func TestBurstMatchesRecordedCount(t *testing.T) {
	cfg := Config{Limit: 15, Refresh: time.Second, Timeout: 3 * time.Second}
	l := NewLimiter(cfg)
	now := time.Date(2026, 12, 17, 3, 40, 0, 0, time.UTC)
	ok, refused := 0, 0
	for i := 0; i < 90; i++ {
		if _, allowed := l.Reserve(now); allowed {
			ok++
		} else {
			refused++
		}
	}
	if ok != 60 || refused != 30 {
		t.Fatalf("burst allowed %d refused %d, recorded 60 and 30", ok, refused)
	}
	// A later quiet second still has a full window: unused permits
	// do not pile up, and the new second is not blocked by the burst.
	later := NewLimiter(cfg)
	if w, allowed := later.Reserve(now); !allowed || w != 0 {
		t.Fatalf("first permit wait %s allowed %v", w, allowed)
	}
	if w, allowed := later.Reserve(now.Add(2 * time.Second)); !allowed || w != 0 {
		t.Fatalf("permit two seconds later wait %s allowed %v", w, allowed)
	}
}
