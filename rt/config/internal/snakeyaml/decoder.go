// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import "strconv"

// This file reproduces UnicodeReader (BOM detection) and the java.nio
// decoders behind it, down to how the JDK decodes in chunks, because the
// chunk in which a malformed sequence falls decides which error SnakeYAML
// reports first.

type encoding int

const (
	encUTF8 encoding = iota
	encUTF16BE
	encUTF16LE
)

// readChunkChars is StreamReader's read size: buffer.length - 1.
const readChunkChars = 1023

// byteDecoder is the InputStreamReader over a UnicodeReader.
type byteDecoder struct {
	data []byte
	pos  int
	enc  encoding
	// tail > 0: input ended inside a multi-byte sequence; the decoder has
	// already handed over the characters before it and reports malformed
	// input of this many bytes on the next read.
	tail int
}

// newByteDecoder applies UnicodeReader.init: three bytes are examined for a
// BOM; UTF-8 is the default. (UTF-32 is not recognised, as in SnakeYAML.)
func newByteDecoder(data []byte) *byteDecoder {
	d := &byteDecoder{data: data}
	var bom [3]byte
	copy(bom[:], data)
	switch {
	case bom[0] == 0xEF && bom[1] == 0xBB && bom[2] == 0xBF:
		d.pos = 3
	case bom[0] == 0xFE && bom[1] == 0xFF:
		d.enc = encUTF16BE
		d.pos = 2
	case bom[0] == 0xFF && bom[1] == 0xFE:
		d.enc = encUTF16LE
		d.pos = 2
	}
	return d
}

type decodeStatus int

const (
	decOK        decodeStatus = iota // a character was decoded
	decOverflow                      // no room in the output
	decUnderflow                     // input ends inside a sequence
	decMalformed
)

// readChunk is one InputStreamReader.read(buffer, 0, 1023). It returns the
// decoded code points; eof is the -1 result; malformed > 0 is the length of
// the MalformedInputException the call throws.
func (d *byteDecoder) readChunk() (cps []rune, eof bool, malformed int) {
	if d.tail > 0 {
		n := d.tail
		d.tail = 0
		return nil, false, n
	}
	space := readChunkChars
loop:
	for d.pos < len(d.data) {
		var r rune
		var n, units int
		var st decodeStatus
		if d.enc == encUTF8 {
			r, n, units, st = d.decodeUTF8(space)
		} else {
			r, n, units, st = d.decodeUTF16(space)
		}
		switch st {
		case decOK:
			cps = append(cps, r)
			d.pos += n
			space -= units
		case decMalformed:
			return nil, false, n
		case decUnderflow:
			rem := len(d.data) - d.pos
			if len(cps) > 0 {
				d.tail = rem
				return cps, false, 0
			}
			return nil, false, rem
		default: // overflow: the buffer is full
			break loop
		}
	}
	if len(cps) == 0 {
		return nil, true, 0
	}
	return cps, false, 0
}

func notContinuation(b byte) bool { return b&0xC0 != 0x80 }

// decodeUTF8 is sun.nio.cs.UTF_8.Decoder.decodeArrayLoop for one character
// with `space` output chars left. For decMalformed, n is the malformed length.
func (d *byteDecoder) decodeUTF8(space int) (r rune, n, units int, st decodeStatus) {
	sa := d.data
	sp := d.pos
	rem := len(sa) - sp
	b1 := sa[sp]
	switch {
	case b1 < 0x80:
		if space < 1 {
			return 0, 0, 0, decOverflow
		}
		return rune(b1), 1, 1, decOK
	case b1>>5 == 0x6 && b1&0x1E != 0: // C2..DF
		if rem < 2 {
			return 0, 0, 0, decUnderflow
		}
		if space < 1 {
			return 0, 0, 0, decOverflow
		}
		b2 := sa[sp+1]
		if notContinuation(b2) {
			return 0, 1, 0, decMalformed
		}
		return rune(b1&0x1F)<<6 | rune(b2&0x3F), 2, 1, decOK
	case b1>>4 == 0xE:
		if rem < 3 || space < 1 {
			if rem > 1 && isMalformed3_2(b1, sa[sp+1]) {
				return 0, 1, 0, decMalformed
			}
			if 3 > rem {
				return 0, 0, 0, decUnderflow
			}
			return 0, 0, 0, decOverflow
		}
		b2, b3 := sa[sp+1], sa[sp+2]
		if isMalformed3_2(b1, b2) || notContinuation(b3) {
			// malformedN(3)
			if b1 == 0xE0 && b2&0xE0 == 0x80 || notContinuation(b2) {
				return 0, 1, 0, decMalformed
			}
			return 0, 2, 0, decMalformed
		}
		c := rune(b1&0x0F)<<12 | rune(b2&0x3F)<<6 | rune(b3&0x3F)
		if c >= 0xD800 && c <= 0xDFFF {
			return 0, 3, 0, decMalformed
		}
		return c, 3, 1, decOK
	case b1>>3 == 0x1E: // F0..F7
		if rem < 4 || space < 2 {
			if b1 > 0xF4 || rem > 1 && isMalformed4_2(b1, sa[sp+1]) {
				return 0, 1, 0, decMalformed
			}
			if rem > 2 && notContinuation(sa[sp+2]) {
				return 0, 2, 0, decMalformed
			}
			if 4 > rem {
				return 0, 0, 0, decUnderflow
			}
			return 0, 0, 0, decOverflow
		}
		b2, b3, b4 := sa[sp+1], sa[sp+2], sa[sp+3]
		uc := rune(b1&0x07)<<18 | rune(b2&0x3F)<<12 | rune(b3&0x3F)<<6 | rune(b4&0x3F)
		if notContinuation(b2) || notContinuation(b3) || notContinuation(b4) || uc < 0x10000 || uc > 0x10FFFF {
			// malformedN(4)
			if b1 > 0xF4 || b1 == 0xF0 && (b2 < 0x90 || b2 > 0xBF) || b1 == 0xF4 && b2&0xF0 != 0x80 || notContinuation(b2) {
				return 0, 1, 0, decMalformed
			}
			if notContinuation(b3) {
				return 0, 2, 0, decMalformed
			}
			return 0, 3, 0, decMalformed
		}
		return uc, 4, 2, decOK
	}
	return 0, 1, 0, decMalformed
}

func isMalformed3_2(b1, b2 byte) bool {
	return b1 == 0xE0 && b2&0xE0 == 0x80 || notContinuation(b2)
}

func isMalformed4_2(b1, b2 byte) bool {
	return b1 == 0xF0 && (b2 < 0x90 || b2 > 0xBF) || b1 == 0xF4 && b2&0xF0 != 0x80 || notContinuation(b2)
}

// decodeUTF16 is sun.nio.cs.UnicodeDecoder.decodeLoop for UTF-16BE/LE.
func (d *byteDecoder) decodeUTF16(space int) (r rune, n, units int, st decodeStatus) {
	rem := len(d.data) - d.pos
	if rem < 2 {
		return 0, 0, 0, decUnderflow
	}
	word := func(at int) rune {
		b1, b2 := d.data[at], d.data[at+1]
		if d.enc == encUTF16BE {
			return rune(b1)<<8 | rune(b2)
		}
		return rune(b2)<<8 | rune(b1)
	}
	c := word(d.pos)
	switch {
	case c >= 0xD800 && c <= 0xDBFF:
		if rem < 4 {
			return 0, 0, 0, decUnderflow
		}
		c2 := word(d.pos + 2)
		if c2 < 0xDC00 || c2 > 0xDFFF {
			return 0, 4, 0, decMalformed
		}
		if space < 2 {
			return 0, 0, 0, decOverflow
		}
		return 0x10000 + (c-0xD800)<<10 + (c2 - 0xDC00), 4, 2, decOK
	case c >= 0xDC00 && c <= 0xDFFF:
		return 0, 2, 0, decMalformed
	}
	if space < 1 {
		return 0, 0, 0, decOverflow
	}
	return c, 2, 1, decOK
}

// javaMalformedMessage is the message of the YAMLException that wraps a
// MalformedInputException.
func javaMalformedMessage(n int) string {
	return "java.nio.charset.MalformedInputException: Input length = " + strconv.Itoa(n)
}

// decodeUTF8Strict is UriEncoder.decode(ByteBuffer): a whole-buffer UTF-8
// decode that reports malformed input. msg is empty on success.
func decodeUTF8Strict(b []byte) (s string, msg string) {
	d := &byteDecoder{data: b}
	var out []rune
	for d.pos < len(d.data) {
		r, n, _, st := d.decodeUTF8(1 << 30)
		switch st {
		case decOK:
			out = append(out, r)
			d.pos += n
		case decMalformed:
			return "", "Input length = " + strconv.Itoa(n)
		default: // underflow: truncated tail
			return "", "Input length = " + strconv.Itoa(len(d.data)-d.pos)
		}
	}
	return string(out), ""
}
