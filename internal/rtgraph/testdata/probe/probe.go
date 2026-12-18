// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package probe is rtgraph's test input: each function reads one thing.
package probe

import (
	"context"
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
	"weak"
)

var home = os.Getenv("HOME")

func Home() string { return home }

func WithTimeout(ctx context.Context) { _, cancel := context.WithTimeout(ctx, time.Second); cancel() }

func WithDeadline(ctx context.Context) {
	_, cancel := context.WithDeadline(ctx, time.Unix(0, 0).UTC())
	cancel()
}

func PoolGet(p *sync.Pool) any { return p.Get() }

func Pointer(x *int) uintptr { return reflect.ValueOf(x).Pointer() }

func WeakValue(p weak.Pointer[int]) *int { return p.Value() }

func Getwd() string { d, _ := os.Getwd(); return d }

func NumCPU() int { return runtime.NumCPU() }

func Unix() string { return time.Unix(0, 0).String() }

func UnixUTC() string { return time.Unix(0, 0).UTC().String() }

func Local(t time.Time) time.Time { return t.Local() }

func Tabwriter() *tabwriter.Writer { return tabwriter.NewWriter(nil, 0, 0, 0, ' ', 0) }

// Pure: values, cancellation, locks, reflection on types.
func Pure(ctx context.Context, m *sync.Mutex, s string) string {
	c, cancel := context.WithCancel(context.WithValue(ctx, home, s))
	defer cancel()
	m.Lock()
	defer m.Unlock()
	_ = c.Err()
	_ = weak.Make(&s)
	return strings.ToUpper(reflect.TypeOf(s).Name()) + time.Duration(5).String()
}

type reader interface{ read() string }

type hostReader struct{}

func (hostReader) read() string { h, _ := os.Hostname(); return h }

// Dynamic reaches hostReader.read only through the interface.
func Dynamic(r reader) string { return r.read() }
