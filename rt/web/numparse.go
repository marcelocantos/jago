// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"math"
	"math/big"
	"strings"
	"unicode/utf16"
)

// Ports of the JDK's integer parsing, which Spring's number conversion
// uses: Character.digit accepts the decimal digits of every script and the
// fullwidth letters, a char is a UTF-16 unit (a digit outside the Basic
// Multilingual Plane is two surrogates and no digit), and the messages of
// the NumberFormatException are the JDK 21 ones (Temurin 21 recorded them).

// digitUnit is Character.digit(unit, radix): -1 for a unit that is no
// digit of the radix.
func digitUnit(u uint16, radix int) int {
	d := -1
	switch {
	case u >= '0' && u <= '9':
		d = int(u - '0')
	case u >= 'a' && u <= 'z':
		d = int(u-'a') + 10
	case u >= 'A' && u <= 'Z':
		d = int(u-'A') + 10
	case u >= 0xFF21 && u <= 0xFF3A: // fullwidth Latin capital letters
		d = int(u-0xFF21) + 10
	case u >= 0xFF41 && u <= 0xFF5A: // fullwidth Latin small letters
		d = int(u-0xFF41) + 10
	case u >= 0x80:
		if v, ok := javaDigit(rune(u)); ok {
			d = v
		}
	}
	if d >= radix {
		return -1
	}
	return d
}

func forInputString(s string, radix int) string {
	m := "For input string: \"" + s + "\""
	if radix != 10 {
		m += fmt.Sprintf(" under radix %d", radix)
	}
	return m
}

// parseJavaInteger is Integer.parseInt(s, radix) for bits 32 and
// Long.parseLong(s, radix) for bits 64: the value, or the message of the
// NumberFormatException.
func parseJavaInteger(s string, radix, bits int) (int64, string) {
	units := utf16.Encode([]rune(s))
	fail := forInputString(s, radix)
	if len(units) == 0 {
		return 0, fail
	}
	negative := false
	limit := int64(-math.MaxInt64)
	if bits == 32 {
		limit = -math.MaxInt32
	}
	i := 0
	if units[0] < '0' {
		switch units[0] {
		case '-':
			negative = true
			limit = math.MinInt64
			if bits == 32 {
				limit = math.MinInt32
			}
		case '+':
		default:
			return 0, fail
		}
		if len(units) == 1 {
			return 0, fail
		}
		i++
	}
	multmin := limit / int64(radix)
	var result int64
	for ; i < len(units); i++ {
		d := digitUnit(units[i], radix)
		if d < 0 || result < multmin {
			return 0, fail
		}
		result *= int64(radix)
		if result < limit+int64(d) {
			return 0, fail
		}
		result -= int64(d)
	}
	if negative {
		return result, ""
	}
	return -result, ""
}

// parseLongRange is Long.parseLong(CharSequence, begin, end, radix) of a
// whole string, whose errors name the index: UUID.fromString uses it.
func parseLongRange(s string, radix int) (int64, *string) {
	units := utf16.Encode([]rune(s))
	at := func(i int) *string {
		m := fmt.Sprintf("Error at index %d in: \"%s\"", i, s)
		return &m
	}
	if len(units) == 0 {
		// An empty range: NumberFormatException("").
		return 0, new(string)
	}
	negative := false
	limit := int64(-math.MaxInt64)
	i := 0
	if units[0] < '0' {
		switch units[0] {
		case '-':
			negative = true
			limit = math.MinInt64
		case '+':
		default:
			return 0, at(i)
		}
		i++
		if i >= len(units) {
			return 0, at(i)
		}
	}
	multmin := limit / int64(radix)
	var result int64
	for ; i < len(units); i++ {
		d := digitUnit(units[i], radix)
		if d < 0 || result < multmin {
			return 0, at(i)
		}
		result *= int64(radix)
		if result < limit+int64(d) {
			return 0, at(i)
		}
		result -= int64(d)
	}
	if negative {
		return result, nil
	}
	return -result, nil
}

// javaDecode is Integer.decode (bits 32) and Long.decode (bits 64).
func javaDecode(nm string, bits int) (int64, string) {
	if nm == "" {
		return 0, "Zero length string"
	}
	radix, index := 10, 0
	negative := false
	switch nm[0] {
	case '-':
		negative = true
		index++
	case '+':
		index++
	}
	switch rest := nm[index:]; {
	case strings.HasPrefix(rest, "0x"), strings.HasPrefix(rest, "0X"):
		index += 2
		radix = 16
	case strings.HasPrefix(rest, "#"):
		index++
		radix = 16
	case strings.HasPrefix(rest, "0") && len(nm) > 1+index:
		index++
		radix = 8
	}
	if strings.HasPrefix(nm[index:], "-") || strings.HasPrefix(nm[index:], "+") {
		return 0, "Sign character in wrong position"
	}
	// The first attempt cannot parse the magnitude of MIN_VALUE; the
	// second is the one whose message a genuine error ends with.
	constant := nm[index:]
	if negative {
		constant = "-" + constant
	}
	return parseJavaInteger(constant, radix, bits)
}

// parseNumberInteger is NumberUtils.parseNumber(text, Byte|Short|Integer|Long):
// whitespace of every kind removed, then Type.decode for a hexadecimal
// text and Type.valueOf for the rest. bits is 8, 16, 32 or 64.
func parseNumberInteger(text string, bits int) (int64, string) {
	s := trimAllWhitespace(text)
	wide := 32
	if bits == 64 {
		wide = 64
	}
	if isHexNumber(s) {
		v, msg := javaDecode(s, wide)
		if msg != "" {
			return 0, msg
		}
		if bits < 32 && (v < -1<<(bits-1) || v > 1<<(bits-1)-1) {
			return 0, fmt.Sprintf("Value %d out of range from input %s", v, s)
		}
		return v, ""
	}
	v, msg := parseJavaInteger(s, 10, wide)
	if msg != "" {
		return 0, msg
	}
	if bits < 32 && (v < -1<<(bits-1) || v > 1<<(bits-1)-1) {
		return 0, "Value out of range. Value:\"" + s + "\" Radix:10"
	}
	return v, ""
}

// parseJavaBigInteger is new BigInteger(s): at most one sign, then digits
// of any script, read in groups the way the JDK does, which is where the
// messages come from.
func parseJavaBigInteger(s string) (*big.Int, string) {
	units := utf16.Encode([]rune(s))
	if len(units) == 0 {
		return nil, "Zero length BigInteger"
	}
	cursor := 0
	sign := 1
	minus, plus := -1, -1
	for i, u := range units {
		if u == '-' {
			minus = i
		}
		if u == '+' {
			plus = i
		}
	}
	if minus >= 0 {
		if minus != 0 || plus >= 0 {
			return nil, "Illegal embedded sign character"
		}
		sign, cursor = -1, 1
	} else if plus >= 0 {
		if plus != 0 {
			return nil, "Illegal embedded sign character"
		}
		cursor = 1
	}
	if cursor == len(units) {
		return nil, "Zero length BigInteger"
	}
	// Leading zeros are skipped without being parsed.
	for cursor < len(units) && digitUnit(units[cursor], 10) == 0 {
		cursor++
	}
	if cursor == len(units) {
		return new(big.Int), ""
	}
	// The remaining digits are parsed in groups of nine, the first group
	// short: a unit that is no digit fails the group with the message of
	// Integer.parseInt on that group's text.
	digits := units[cursor:]
	first := len(digits) % 9
	if first == 0 {
		first = 9
	}
	var ascii strings.Builder
	group := func(from, to int) string {
		text := string(utf16.Decode(digits[from:to]))
		v, msg := parseJavaInteger(text, 10, 32)
		if msg != "" {
			return msg
		}
		_ = v
		for _, u := range digits[from:to] {
			ascii.WriteByte(byte('0' + digitUnit(u, 10)))
		}
		return ""
	}
	if msg := group(0, first); msg != "" {
		return nil, msg
	}
	for i := first; i < len(digits); i += 9 {
		if msg := group(i, i+9); msg != "" {
			return nil, msg
		}
	}
	v, _ := new(big.Int).SetString(ascii.String(), 10)
	if sign < 0 {
		v.Neg(v)
	}
	return v, ""
}
