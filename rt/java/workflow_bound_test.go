// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"errors"
	"testing"
)

// On a thread bound to a Temporal workflow (BindWorkflow), the clock,
// randomness, sleeping and new threads fail with NondeterministicCall,
// which no translated catch takes (Caught returns nil); unbound, and
// on other goroutines meanwhile, they work.
func TestWorkflowThreadRefusesNondeterminism(t *testing.T) {
	calls := map[string]func(th *Thread){
		"System.currentTimeMillis": func(*Thread) { CurrentTimeMillis() },
		"System.nanoTime":          func(*Thread) { NanoTime() },
		"Instant.now":              func(*Thread) { InstantNow() },
		"LocalDate.now":            func(*Thread) { LocalDateNow() },
		"LocalDateTime.now":        func(*Thread) { LocalDateTimeNow() },
		"new Date()":               func(*Thread) { NewDate() },
		"UUID.randomUUID":          func(*Thread) { UUIDRandom() },
		"SecureRandom.nextBytes":   func(*Thread) { (&SecureRandom{}).NextBytes(make([]int8, 4)) },
		"Thread.sleep":             func(th *Thread) { ThreadSleep(th, 1) },
		"Thread.start":             func(*Thread) { NewThread(nil, "t").Start() },
		// Identity hashes differ between processes (🎯T39 review): the
		// default hashCode and toString, and hashing an identity key.
		"Object.hashCode":             func(*Thread) { NewObject().HashCode() },
		"new Object().toString()":     func(*Thread) { ToString(NewObject()) },
		"HashMap with an Object key":  func(*Thread) { NewHashMap().Put(NewObject(), "a") },
		"identity hash of a Go value": func(*Thread) { IdentityHashCode(&struct{ x int }{}) },
		// The process-default mark itself, and readers that call it.
		"ProcessDefault":                 func(*Thread) { ProcessDefault("a process default") },
		"the default zone":               func(*Thread) { NewDateMillis(0).ToString() },
		"the default locale":             func(*Thread) { StringToUpperCaseDefault("a") },
		"a system property":              func(*Thread) { SystemGetProperty("user.dir") },
		"string concatenation of a Date": func(*Thread) { Concat("at ", ToString(NewDateMillis(0))) },
		// A timed wait reads the clock (an untimed or uncontended one
		// does not).
		"a timed wait for a held lock": func(th *Thread) {
			l := NewReentrantLock()
			l.Lock(NewThread(nil, "holder"))
			l.TryLockFor(th, 1, TimeUnitSeconds)
		},
		"a timed condition wait": func(th *Thread) {
			l := NewReentrantLock()
			l.Lock(th)
			l.NewCondition().AwaitFor(th, 1, TimeUnitSeconds)
		},
	}
	for name, call := range calls {
		th := NewThread(nil, "workflow-method-x")
		func() {
			defer BindWorkflow(th)()
			defer func() {
				p := recover()
				var n NondeterministicCall
				if err, ok := p.(error); !ok || !errors.As(err, &n) {
					t.Errorf("%s on a workflow thread: got %v, want a NondeterministicCall", name, p)
				}
				if Caught(p) != nil {
					t.Errorf("%s: a translated catch would take the fault", name)
				}
			}()
			done := make(chan any)
			go func() {
				// Another goroutine is not the workflow's.
				defer func() { done <- recover() }()
				CurrentTimeMillis()
			}()
			if p := <-done; p != nil {
				t.Errorf("%s: another goroutine failed while a workflow ran: %v", name, p)
			}
			call(th)
		}()
		// Unbound, the same call works.
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s off a workflow thread: %v", name, p)
				}
			}()
			if name != "Thread.start" {
				call(NewThread(nil, "plain"))
			}
		}()
	}
}
