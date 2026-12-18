// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "math"

// Format specifiers: %[argument_index$][flags][width][.precision]conversion
// (java.util.Formatter's Javadoc), parsed by hand and checked as they are
// built. What each check throws, and in which order, is measured on the
// JVM (see the header of format.go).

// The flags of a specifier. ffUpper is not a flag in the format string: it
// marks a conversion written in upper case (%S, %X), and the JVM's messages
// list it with the flags.
const (
	ffLeft  = 1 << iota // '-'
	ffAlt               // '#'
	ffPlus              // '+'
	ffSpace             // ' '
	ffZero              // '0'
	ffGroup             // ','
	ffParen             // '('
	ffPrev              // '<': reuse the previous argument
	ffUpper             // '^'
)

// fmtFlagOrder is the order flags are named in a message.
const fmtFlagOrder = "-^#+ 0,(<"

var fmtFlagBits = [...]uint16{ffLeft, ffUpper, ffAlt, ffPlus, ffSpace, ffZero, ffGroup, ffParen, ffPrev}

func flagBit(c byte) uint16 {
	switch c {
	case '-':
		return ffLeft
	case '#':
		return ffAlt
	case '+':
		return ffPlus
	case ' ':
		return ffSpace
	case '0':
		return ffZero
	case ',':
		return ffGroup
	case '(':
		return ffParen
	case '<':
		return ffPrev
	}
	return 0
}

// flagsText names the flags in fl, in the order of fmtFlagOrder.
func flagsText(fl uint16) string {
	var b [9]byte
	n := 0
	for i, bit := range fmtFlagBits {
		if fl&bit != 0 {
			b[n] = fmtFlagOrder[i]
			n++
		}
	}
	return string(b[:n])
}

// fspec is one format specifier and the literal text before it.
type fspec struct {
	pre   string // the text between the previous specifier and this one
	idx   int32  // explicit argument index, -1 for '<', 0 for the next argument
	flags uint16
	width int32 // -1 for none
	prec  int32 // -1 for none
	conv  byte  // the conversion in lower case ('t' for date and time)
	upper bool  // the conversion was written in upper case
	dt    uint16
}

func unknownConversion(s string) Throwable {
	return newFormatError(unknownFormatConversionClass, "Conversion = '"+s+"'")
}

// String is the specifier as the JVM's messages show it.
func (sp *fspec) String() string {
	b := []byte{'%'}
	b = append(b, flagsText(sp.flags&^ffUpper)...)
	if sp.idx > 0 {
		b = append(b, itoa(int(sp.idx))...)
		b = append(b, '$')
	}
	if sp.width >= 0 {
		b = append(b, itoa(int(sp.width))...)
	}
	if sp.prec >= 0 {
		b = append(b, '.')
		b = append(b, itoa(int(sp.prec))...)
	}
	c := sp.conv
	if sp.upper {
		c -= 'a' - 'A'
	}
	b = append(b, c)
	if sp.conv == 't' {
		dt := sp.dt
		if sp.upper && dt >= 'a' && dt <= 'z' {
			dt -= 'a' - 'A'
		}
		b = append(b, fromUnits([]uint16{dt})...)
	}
	return string(b)
}

// convText is the conversion as the exceptions name it: in lower case,
// and for a date or time the suffix.
func (sp *fspec) convText() string {
	if sp.conv == 't' {
		return fromUnits([]uint16{sp.dt})
	}
	return string(rune(sp.conv))
}

func (sp *fspec) missingArgument() Throwable {
	return newFormatError(missingFormatArgumentClass, "Format specifier '"+sp.String()+"'")
}

func (sp *fspec) flagMismatch(bad uint16) Throwable {
	return newFormatError(formatFlagsMismatchClass, "Conversion = "+sp.convText()+", Flags = "+flagsText(bad))
}

func (sp *fspec) illegalFlags() Throwable {
	return newFormatError(illegalFormatFlagsClass, "Flags = '"+flagsText(sp.flags)+"'")
}

func (sp *fspec) missingWidth() Throwable {
	return newFormatError(missingFormatWidthClass, sp.String())
}

func (sp *fspec) badPrecision() Throwable {
	return newFormatError(illegalFormatPrecisionClass, itoa(int(sp.prec)))
}

func (sp *fspec) badWidth() Throwable {
	return newFormatError(illegalFormatWidthClass, itoa(int(sp.width)))
}

func (sp *fspec) badArgument(arg any) Throwable {
	return newFormatError(illegalFormatConversionClass, sp.convText()+" != "+GetClass(arg).GetName())
}

// unitAt is the first UTF-16 unit of the character at s[i].
func unitAt(s string, i int) uint16 {
	r, _ := decodeUnit(s[i:])
	if r >= 0x10000 {
		hi, _ := utf16Split(r)
		return hi
	}
	return uint16(r)
}

func utf16Split(r rune) (uint16, uint16) {
	r -= 0x10000
	return uint16(0xD800 + (r>>10)&0x3FF), uint16(0xDC00 + r&0x3FF)
}

func isLetterOrPercent(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '%'
}

// fmtDecimal reads the digits at s[i:], giving the value, the position
// after them, and math.MinInt32 for a value that overflows an int.
func fmtDecimal(s string, i int) (v int64, next int) {
	v = 0
	over := false
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		if !over {
			v = v*10 + int64(s[i]-'0')
			if v > math.MaxInt32 {
				over = true
			}
		}
		i++
	}
	if over {
		v = math.MinInt32
	}
	return v, i
}

// fmtParse parses every specifier of s, appending them to specs, and
// returns the text after the last. It throws the exceptions of a malformed
// or illegal specifier before anything has been printed.
func fmtParse(s string, specs []fspec) ([]fspec, string) {
	lit := 0
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		var sp fspec
		sp.pre = s[lit:i]
		j := sp.parse(s, i+1)
		sp.check()
		specs = append(specs, sp)
		lit = j
		i = j - 1
	}
	return specs, s[lit:]
}

// parse reads the specifier whose text starts at s[p] (after the '%') and
// returns the position after it. The whole specifier is scanned first: one
// that cannot be read to a conversion letter is an unknown conversion named
// by its first character, and only then are the problems found on the way
// (an index of zero or beyond an int, a repeated flag, a width or precision
// beyond an int) thrown, in the order they were met.
func (sp *fspec) parse(s string, p int) int {
	start := p
	n := len(s)
	sp.width, sp.prec = -1, -1
	var pending Throwable
	malformed := func() Throwable {
		if start >= n {
			return unknownConversion("%")
		}
		return unknownConversion(fromUnits([]uint16{unitAt(s, start)}))
	}
	// An argument index: digits then '$'.
	j := p
	for j < n && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j > p && j < n && s[j] == '$' {
		v, _ := fmtDecimal(s, p)
		switch v {
		case math.MinInt32:
			pending = newFormatError(illegalFormatArgumentIdxClass, "Format argument index: (not representable as int)")
		case 0:
			pending = newFormatError(illegalFormatArgumentIdxClass, "Illegal format argument index = 0")
		}
		sp.idx = int32(v)
		p = j + 1
	}
	// Flags.
	for p < n {
		bit := flagBit(s[p])
		if bit == 0 {
			break
		}
		if sp.flags&bit != 0 && pending == nil {
			pending = newFormatError(duplicateFormatFlagsClass, "Flags = '"+string(rune(s[p]))+"'")
		}
		sp.flags |= bit
		p++
	}
	if sp.flags&ffPrev != 0 {
		sp.idx = -1
	}
	// Width.
	if p < n && s[p] >= '1' && s[p] <= '9' {
		v, q := fmtDecimal(s, p)
		sp.width = int32(v)
		p = q
		if sp.width < 0 && pending == nil {
			pending = sp.badWidth()
		}
	}
	// Precision.
	if p < n && s[p] == '.' {
		if p+1 >= n || s[p+1] < '0' || s[p+1] > '9' {
			panic(malformed())
		}
		v, q := fmtDecimal(s, p+1)
		sp.prec = int32(v)
		p = q
		if sp.prec < 0 && pending == nil {
			pending = sp.badPrecision()
		}
	}
	// Conversion.
	if p >= n || !isLetterOrPercent(s[p]) {
		panic(malformed())
	}
	c := s[p]
	p++
	if pending != nil {
		panic(pending)
	}
	if c == 't' || c == 'T' {
		if p >= n || !isLetterOrPercent(s[p]) {
			panic(unknownConversion(string(rune(c))))
		}
		sp.dt = unitAt(s, p)
		p++
	}
	switch c {
	case 'b', 'h', 's', 'c', 'x', 'e', 'g', 'a', 't':
		sp.conv = c
	case 'B', 'H', 'S', 'C', 'X', 'E', 'G', 'A', 'T':
		sp.conv = c + ('a' - 'A')
		sp.upper = true
		sp.flags |= ffUpper
	case 'd', 'o', 'f', '%', 'n':
		sp.conv = c
	default:
		panic(unknownConversion(string(rune(c))))
	}
	return p
}

// check applies the rules of the conversion to the flags, width and
// precision, throwing the first that fails.
func (sp *fspec) check() {
	switch sp.conv {
	case 'b', 'h', 's':
		sp.checkGeneral()
	case 'c':
		sp.checkCharacter()
	case 'd', 'o', 'x':
		sp.checkInteger()
	case 'e', 'f', 'g', 'a':
		sp.checkFloat()
	case 't':
		sp.checkDateTime()
	case '%':
		sp.checkPercent()
	case 'n':
		sp.checkLine()
	}
}

const ffIgnored = ffPrev | ffUpper

// onlyFlags throws the mismatch of any flag outside allowed.
func (sp *fspec) onlyFlags(allowed uint16) {
	if bad := sp.flags &^ (allowed | ffIgnored); bad != 0 {
		panic(sp.flagMismatch(bad))
	}
}

func (sp *fspec) noPrecision() {
	if sp.prec >= 0 {
		panic(sp.badPrecision())
	}
}

func (sp *fspec) leftNeedsWidth() {
	if sp.flags&ffLeft != 0 && sp.width < 0 {
		panic(sp.missingWidth())
	}
}

func (sp *fspec) checkGeneral() {
	if sp.conv != 's' && sp.flags&ffAlt != 0 {
		panic(sp.flagMismatch(ffAlt))
	}
	sp.leftNeedsWidth()
	if sp.conv == 's' {
		sp.onlyFlags(ffLeft | ffAlt)
	} else {
		sp.onlyFlags(ffLeft)
	}
}

func (sp *fspec) checkCharacter() {
	sp.noPrecision()
	sp.onlyFlags(ffLeft)
	sp.leftNeedsWidth()
}

func (sp *fspec) checkInteger() {
	sp.checkNumber()
	sp.noPrecision()
	if sp.conv == 'd' {
		sp.onlyFlags(ffLeft | ffPlus | ffSpace | ffZero | ffGroup | ffParen)
	} else {
		sp.onlyFlags(ffLeft | ffAlt | ffPlus | ffSpace | ffZero | ffParen)
	}
}

// checkNumber is what integer and floating-point specifiers share: width
// for '-' and '0', and flags that exclude each other.
func (sp *fspec) checkNumber() {
	if sp.flags&(ffLeft|ffZero) != 0 && sp.width < 0 {
		panic(sp.missingWidth())
	}
	if sp.flags&(ffPlus|ffSpace) == ffPlus|ffSpace || sp.flags&(ffLeft|ffZero) == ffLeft|ffZero {
		panic(sp.illegalFlags())
	}
}

func (sp *fspec) checkFloat() {
	sp.checkNumber()
	switch sp.conv {
	case 'e':
		sp.onlyFlags(ffLeft | ffAlt | ffPlus | ffSpace | ffZero | ffParen)
	case 'g':
		sp.onlyFlags(ffLeft | ffPlus | ffSpace | ffZero | ffGroup | ffParen)
	case 'a':
		sp.onlyFlags(ffLeft | ffAlt | ffPlus | ffSpace | ffZero)
	}
}

func (sp *fspec) checkDateTime() {
	sp.noPrecision()
	if !dateSuffixValid(sp.dt) {
		panic(unknownConversion("t" + fromUnits([]uint16{sp.dt})))
	}
	sp.onlyFlags(ffLeft)
	sp.leftNeedsWidth()
}

func (sp *fspec) checkPercent() {
	sp.noPrecision()
	if sp.flags&^(ffLeft|ffUpper) != 0 {
		panic(sp.illegalFlags())
	}
	if sp.flags&ffLeft != 0 && sp.width < 0 {
		// The message of this one names neither index nor width.
		bare := *sp
		bare.idx = 0
		panic(bare.missingWidth())
	}
}

func (sp *fspec) checkLine() {
	sp.noPrecision()
	if sp.width >= 0 {
		panic(sp.badWidth())
	}
	if sp.flags&^ffUpper != 0 {
		panic(sp.illegalFlags())
	}
}
