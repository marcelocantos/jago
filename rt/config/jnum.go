// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// javaDouble formats f as Java's Double.toString does.
func javaDouble(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	// Shortest digits that round-trip, as Java 19 and later print them.
	e := strconv.FormatFloat(math.Abs(f), 'e', -1, 64)
	if !strings.Contains(e, ".") {
		// One shortest digit: Java picks the closest two-digit decimal
		// (4.9E-324, not 5.0E-324), which is the same digit when it ends in 0.
		e = strconv.FormatFloat(math.Abs(f), 'e', 1, 64)
	}
	mant, expStr, _ := strings.Cut(e, "e")
	exp, _ := strconv.Atoi(expStr)
	digits := strings.Replace(mant, ".", "", 1)
	if len(digits) == 2 && digits[1] == '0' {
		digits = digits[:1]
	}
	sign := ""
	if f < 0 {
		sign = "-"
	}
	abs := math.Abs(f)
	if abs >= 1e-3 && abs < 1e7 {
		switch {
		case exp >= 0:
			intLen := exp + 1
			for len(digits) < intLen {
				digits += "0"
			}
			frac := digits[intLen:]
			if frac == "" {
				frac = "0"
			}
			return sign + digits[:intLen] + "." + frac
		default:
			return sign + "0." + strings.Repeat("0", -exp-1) + digits
		}
	}
	frac := digits[1:]
	if frac == "" {
		frac = "0"
	}
	return sign + digits[:1] + "." + frac + "E" + strconv.Itoa(exp)
}

// javaDoubleSyntax is the grammar Double.valueOf accepts (after trimming):
// a sign, then NaN, Infinity, a hexadecimal significand with a binary
// exponent, or decimal digits with an optional exponent; an optional
// float or double suffix.
var javaDoubleSyntax = regexp.MustCompile(`^[+-]?(?:NaN|Infinity|(?:(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?|0[xX](?:[0-9a-fA-F]+\.?[0-9a-fA-F]*|\.[0-9a-fA-F]+)[pP][+-]?[0-9]+)[fFdD]?)$`)

// javaParseDouble is Double.valueOf(String).
func javaParseDouble(s string) (float64, error) {
	s = javaTrim(s)
	if !javaDoubleSyntax.MatchString(s) {
		return 0, errors.New("NumberFormatException: For input string: \"" + s + "\"")
	}
	neg := strings.HasPrefix(s, "-")
	body := strings.TrimLeft(s, "+-")
	switch body {
	case "NaN":
		return math.NaN(), nil
	case "Infinity":
		if neg {
			return math.Inf(-1), nil
		}
		return math.Inf(1), nil
	}
	if !strings.HasPrefix(strings.ToLower(body), "0x") {
		body = strings.TrimRight(body, "fFdD")
	} else if strings.ContainsAny(body[len(body)-1:], "fFdD") {
		body = body[:len(body)-1]
	}
	f, err := strconv.ParseFloat(body, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, err
	}
	if neg {
		f = -f
	}
	return f, nil
}

// javaParseInteger is Integer.valueOf / Long.valueOf / new BigInteger for
// a radix: an optional sign, then at least one digit. bits is 32 or 64,
// or 0 for BigInteger.
func javaParseInteger(s string, radix, bits int) (*big.Int, bool) {
	body := s
	if strings.HasPrefix(body, "-") || strings.HasPrefix(body, "+") {
		body = body[1:]
	}
	if body == "" {
		return nil, false
	}
	for _, c := range body {
		d := -1
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'z':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'Z':
			d = int(c-'A') + 10
		}
		if d < 0 || d >= radix {
			return nil, false
		}
	}
	n, ok := new(big.Int).SetString(strings.TrimPrefix(s, "+"), radix)
	if !ok {
		return nil, false
	}
	if bits > 0 {
		limit := new(big.Int).Lsh(big.NewInt(1), uint(bits-1))
		if n.Cmp(limit) >= 0 || n.Cmp(new(big.Int).Neg(limit)) < 0 {
			return nil, false
		}
	}
	return n, true
}
