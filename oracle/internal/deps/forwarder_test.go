// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package deps

import (
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestForwarderCountsRefusedConnections(t *testing.T) {
	f, err := Forward("127.0.0.1:0", "127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.SetDown(true)
	for i := 0; i < 3; i++ {
		c, dialErr := net.Dial("tcp", f.Addr())
		if dialErr == nil {
			c.Close()
		}
		time.Sleep(15 * time.Millisecond)
	}
	deadline := time.Now().Add(2 * time.Second)
	var n int
	var last time.Time
	var gap time.Duration
	for time.Now().Before(deadline) {
		n, last, gap = f.Refusals()
		if n >= 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n < 3 {
		t.Fatalf("refusals = %d, want at least 3", n)
	}
	if last.IsZero() {
		t.Fatal("the latest refusal has no time")
	}
	if gap <= 0 {
		t.Fatal("consecutive refusals must record a gap")
	}
	f.SetDown(false)
	f.SetDown(true)
	n, _, _ = f.Refusals()
	if n != 0 {
		t.Fatalf("a new outage must start its count at 0, got %d", n)
	}
}

func TestForwarderCountsProduceAndRelaysMetadata(t *testing.T) {
	up := fakeKafka(t)
	f, err := Forward("127.0.0.1:0", up)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.SetDown(true)

	// Metadata is answered, so the client can send Produce on the next
	// connection. Produce is reset and counted. A second metadata is not.
	if err := exchangeKafka(f.Addr(), 3, false); err != nil {
		t.Fatal(err)
	}
	if err := exchangeKafka(f.Addr(), 0, true); err != nil {
		t.Fatal(err)
	}
	if err := exchangeKafka(f.Addr(), 3, false); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	var n, other int
	for time.Now().Before(deadline) {
		n, _, _ = f.Refusals()
		other = f.OtherRefusals()
		if n >= 1 && other >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n != 1 {
		t.Fatalf("produce attempts = %d, want 1", n)
	}
	if other != 2 {
		t.Fatalf("metadata requests = %d, want 2", other)
	}
}

// fakeKafka accepts Kafka frames and answers each with a two-byte body.
func fakeKafka(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				for {
					var szb [4]byte
					if _, err := io.ReadFull(c, szb[:]); err != nil {
						return
					}
					sz := int(szb[0])<<24 | int(szb[1])<<16 | int(szb[2])<<8 | int(szb[3])
					if sz < 0 || sz > 1<<20 {
						return
					}
					if _, err := io.ReadFull(c, make([]byte, sz)); err != nil {
						return
					}
					if _, err := c.Write([]byte{0, 0, 0, 2, 0, 0}); err != nil {
						return
					}
				}
			}(c)
		}
	}()
	return ln.Addr().String()
}

// exchangeKafka writes one request. reset means the forwarder must drop
// the connection instead of returning a response.
func exchangeKafka(addr string, api uint16, reset bool) error {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer c.Close()
	var buf [6]byte
	buf[3] = 2
	buf[4] = byte(api >> 8)
	buf[5] = byte(api)
	if _, err := c.Write(buf[:]); err != nil {
		return err
	}
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var resp [6]byte
	_, err = io.ReadFull(c, resp[:])
	if reset {
		if err == nil {
			return fmt.Errorf("api %d was answered; want the connection reset", api)
		}
		return nil
	}
	return err
}
