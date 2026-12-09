// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package pgwire is a PostgreSQL wire-protocol proxy that records what an
// application asks of its database: each statement with its bind values,
// per connection and in order, and the transactions they ran in. It
// forwards bytes unchanged except where a trigger tells it to hold or drop
// a commit.
package pgwire

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Startup codes (the int32 after the length in an untyped first message).
const (
	codeProtocol3   = 196608
	codeSSLRequest  = 80877103
	codeGSSENC      = 80877104
	codeCancel      = 80877102
	maxMessageBytes = 1 << 30
)

// readStartup reads an untyped startup-phase message.
func readStartup(r *bufio.Reader) (raw []byte, code uint32, err error) {
	var hdr [8]byte
	if _, err = io.ReadFull(r, hdr[:]); err != nil {
		return nil, 0, err
	}
	n := binary.BigEndian.Uint32(hdr[0:4])
	if n < 8 || n > maxMessageBytes {
		return nil, 0, fmt.Errorf("pgwire: startup length %d", n)
	}
	raw = make([]byte, n)
	copy(raw, hdr[:])
	if _, err = io.ReadFull(r, raw[8:]); err != nil {
		return nil, 0, err
	}
	return raw, binary.BigEndian.Uint32(hdr[4:8]), nil
}

// readMessage reads one typed message. raw is the whole message as it
// came off the wire; body excludes the type byte and length.
func readMessage(r *bufio.Reader) (typ byte, body, raw []byte, err error) {
	var hdr [5]byte
	if _, err = io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, nil, err
	}
	n := binary.BigEndian.Uint32(hdr[1:5])
	if n < 4 || n > maxMessageBytes {
		return 0, nil, nil, fmt.Errorf("pgwire: message %q length %d", hdr[0], n)
	}
	raw = make([]byte, 1+n)
	copy(raw, hdr[:])
	if _, err = io.ReadFull(r, raw[5:]); err != nil {
		return 0, nil, nil, err
	}
	return hdr[0], raw[5:], raw, nil
}

// buf decodes message bodies. Any read past the end sets err and
// returns zero values, so callers check err once at the end.
type buf struct {
	b   []byte
	err error
}

var errShort = errors.New("pgwire: short message")

func (m *buf) byte1() byte {
	if m.err != nil || len(m.b) < 1 {
		m.err = errShort
		return 0
	}
	v := m.b[0]
	m.b = m.b[1:]
	return v
}

func (m *buf) int16() int16 {
	if m.err != nil || len(m.b) < 2 {
		m.err = errShort
		return 0
	}
	v := int16(binary.BigEndian.Uint16(m.b))
	m.b = m.b[2:]
	return v
}

func (m *buf) int32() int32 {
	if m.err != nil || len(m.b) < 4 {
		m.err = errShort
		return 0
	}
	v := int32(binary.BigEndian.Uint32(m.b))
	m.b = m.b[4:]
	return v
}

func (m *buf) cstring() string {
	if m.err != nil {
		return ""
	}
	for i, c := range m.b {
		if c == 0 {
			s := string(m.b[:i])
			m.b = m.b[i+1:]
			return s
		}
	}
	m.err = errShort
	return ""
}

func (m *buf) bytes(n int) []byte {
	if m.err != nil || n < 0 || len(m.b) < n {
		m.err = errShort
		return nil
	}
	v := append([]byte(nil), m.b[:n]...)
	m.b = m.b[n:]
	return v
}

// startupParams decodes the key/value pairs of a protocol-3 startup
// message.
func startupParams(raw []byte) map[string]string {
	m := &buf{b: raw[8:]}
	out := map[string]string{}
	for {
		k := m.cstring()
		if m.err != nil || k == "" {
			return out
		}
		out[k] = m.cstring()
	}
}

// pgError is the part of an ErrorResponse the recording keeps.
type pgError struct {
	Severity string
	Code     string
	Message  string
}

func parseError(body []byte) pgError {
	m := &buf{b: body}
	var e pgError
	for {
		f := m.byte1()
		if m.err != nil || f == 0 {
			return e
		}
		v := m.cstring()
		switch f {
		case 'V':
			e.Severity = v
		case 'S':
			if e.Severity == "" {
				e.Severity = v
			}
		case 'C':
			e.Code = v
		case 'M':
			e.Message = v
		}
	}
}

// errorResponse builds an ErrorResponse message to send to a client.
func errorResponse(code, msg string) []byte {
	var body []byte
	add := func(f byte, v string) {
		body = append(body, f)
		body = append(body, v...)
		body = append(body, 0)
	}
	add('S', "FATAL")
	add('V', "FATAL")
	add('C', code)
	add('M', msg)
	body = append(body, 0)
	out := []byte{'E', 0, 0, 0, 0}
	binary.BigEndian.PutUint32(out[1:], uint32(4+len(body)))
	return append(out, body...)
}
