// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// DateTimeFormatter, ported from JDK 21's java.time.format: the
// builder's pattern parsing and adjacent-value parsing, the
// printer-parsers (numbers with their sign styles, reduced values,
// fractions, text, literals, settings, offsets, instants, zone ids),
// the print and parse contexts with optional sections, and Parsed with
// its resolution and cross-checks. Text is the default locale's
// (English, needEnglishDefault). Pattern letters the runtime does not
// implement are refused with UnsupportedOperationException.

type DateTimeFormatter struct {
	pp       *compositePP
	resolver int
}

const (
	resolveStrict = iota
	resolveSmart
	resolveLenient
)

var dateTimeFormatterClass = jdkClass("java.time.format.DateTimeFormatter", KindClass)

func (f *DateTimeFormatter) Class_() *Class { return dateTimeFormatterClass }

func needFormatter(f *DateTimeFormatter) *DateTimeFormatter {
	if f == nil {
		panic(NewNullPointerException("formatter"))
	}
	return f
}

// ToString is DateTimeFormatter.toString: the printer-parser without
// its outer brackets.
func (f *DateTimeFormatter) ToString() string {
	s := f.pp.String()
	if !strings.HasPrefix(s, "[") {
		s = s[1 : len(s)-1]
	}
	return s
}

var (
	monthNames = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	dayNames   = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
)

// The pattern letters jago implements; the others the JDK knows are
// refused.
const (
	jdkPatternLetters = "GuyDMLdQqYwWEecFaBhKkHmsSAnNVvzOXxZp"
	patternLetters    = "uyDMLdQqEahKkHmsSn"
)

// fieldQuarterOfYear is IsoFields.QUARTER_OF_YEAR.
var fieldQuarterOfYear = &ChronoField{text: "QuarterOfYear", minS: 1, minL: 1, maxS: 4, maxL: 4}

// Sign styles.
const (
	signNormal = iota
	signAlways
	signNever
	signNotNegative
	signExceedsPad
)

var signNames = []string{"NORMAL", "ALWAYS", "NEVER", "NOT_NEGATIVE", "EXCEEDS_PAD"}

// signParse is SignStyle.parse.
func signParse(style int, positive, strict, fixedWidth bool) bool {
	switch style {
	case signNormal:
		return !positive || !strict
	case signAlways, signExceedsPad:
		return true
	}
	return !strict && !fixedWidth
}

// Text styles.
const (
	styleFull = iota
	styleFullStandalone
	styleShort
	styleShortStandalone
	styleNarrow
	styleNarrowStandalone
)

var styleNames = []string{"FULL", "FULL_STANDALONE", "SHORT", "SHORT_STANDALONE", "NARROW", "NARROW_STANDALONE"}

// dtpp is DateTimePrinterParser.
type dtpp interface {
	format(c *printCtx, buf *[]uint16) bool
	parse(c *parseCtx, text []uint16, pos int) int
	String() string
}

func appendASCII(buf *[]uint16, s string) {
	for i := 0; i < len(s); i++ {
		*buf = append(*buf, uint16(s[i]))
	}
}

// printCtx is DateTimePrintContext.
type printCtx struct {
	temporal any
	optional int
}

// fieldValue is DateTimePrintContext.getValue(field).
func (c *printCtx) fieldValue(f *ChronoField) (int64, bool) {
	if c.optional > 0 && !fieldSupported(c.temporal, f) {
		return 0, false
	}
	return fieldGetLong(c.temporal, f), true
}

// fieldSupported is isSupported(field), with QUARTER_OF_YEAR.
func fieldSupported(t any, f *ChronoField) bool {
	if f == fieldQuarterOfYear {
		return temporalSupports(t, fieldMonthOfYear) && isIsoTemporal(t)
	}
	return temporalSupports(t, f)
}

func isIsoTemporal(t any) bool {
	switch t.(type) {
	case *LocalDate, *LocalDateTime, *OffsetDateTime, *ZonedDateTime, *parsed:
		return true
	}
	return false
}

// fieldGetLong is getLong(field), with QUARTER_OF_YEAR.
func fieldGetLong(t any, f *ChronoField) int64 {
	if f == fieldQuarterOfYear {
		if !fieldSupported(t, f) {
			panic(f.unsupported())
		}
		return (temporalGetLong(t, fieldMonthOfYear) + 2) / 3
	}
	return temporalGetLong(t, f)
}

// parseCtx is DateTimeParseContext.
type parseCtx struct {
	caseSensitive, strict bool
	parsed                []*parsed
}

func newParseCtx() *parseCtx {
	return &parseCtx{caseSensitive: true, strict: true, parsed: []*parsed{newParsed()}}
}

func (c *parseCtx) cur() *parsed { return c.parsed[len(c.parsed)-1] }

// copy is DateTimeParseContext.copy: the settings, a fresh Parsed.
func (c *parseCtx) copy() *parseCtx {
	n := newParseCtx()
	n.caseSensitive, n.strict = c.caseSensitive, c.strict
	return n
}

func (c *parseCtx) startOptional() { c.parsed = append(c.parsed, c.cur().copy()) }

func (c *parseCtx) endOptional(ok bool) {
	n := len(c.parsed)
	if ok {
		c.parsed = append(c.parsed[:n-2], c.parsed[n-1])
	} else {
		c.parsed = c.parsed[:n-1]
	}
}

func (c *parseCtx) setParsedField(f *ChronoField, v int64, errPos, succPos int) int {
	p := c.cur()
	old, had := p.fields[f]
	p.put(f, v)
	if had && old != v {
		return ^errPos
	}
	return succPos
}

func (c *parseCtx) getParsed(f *ChronoField) (int64, bool) {
	v, ok := c.cur().fields[f]
	return v, ok
}

func charEqualsIgnoreCase(a, b uint16) bool {
	return a == b || toUpperUnit(a) == toUpperUnit(b) || toLowerUnit(a) == toLowerUnit(b)
}

func toUpperUnit(c uint16) uint16 { return uint16(CharacterToUpperCase(c)) }
func toLowerUnit(c uint16) uint16 { return uint16(CharacterToLowerCase(c)) }

func (c *parseCtx) charEquals(a, b uint16) bool {
	if c.caseSensitive {
		return a == b
	}
	return charEqualsIgnoreCase(a, b)
}

// subSequenceEquals compares length units of a at aoff and b at boff.
func (c *parseCtx) subSequenceEquals(a []uint16, aoff int, b []uint16, boff, length int) bool {
	if aoff+length > len(a) || boff+length > len(b) {
		return false
	}
	for i := 0; i < length; i++ {
		if !c.charEquals(a[aoff+i], b[boff+i]) {
			return false
		}
	}
	return true
}

// compositePP is CompositePrinterParser.
type compositePP struct {
	pps      []dtpp
	optional bool
}

func (p *compositePP) format(c *printCtx, buf *[]uint16) bool {
	n := len(*buf)
	if p.optional {
		c.optional++
		defer func() { c.optional-- }()
	}
	for _, pp := range p.pps {
		if !pp.format(c, buf) {
			*buf = (*buf)[:n]
			return true
		}
	}
	return true
}

func (p *compositePP) parse(c *parseCtx, text []uint16, position int) int {
	if p.optional {
		c.startOptional()
		pos := position
		for _, pp := range p.pps {
			pos = pp.parse(c, text, pos)
			if pos < 0 {
				c.endOptional(false)
				return position
			}
		}
		c.endOptional(true)
		return pos
	}
	for _, pp := range p.pps {
		position = pp.parse(c, text, position)
		if position < 0 {
			break
		}
	}
	return position
}

func (p *compositePP) String() string {
	var b strings.Builder
	if p.optional {
		b.WriteByte('[')
	} else {
		b.WriteByte('(')
	}
	for _, pp := range p.pps {
		b.WriteString(pp.String())
	}
	if p.optional {
		b.WriteByte(']')
	} else {
		b.WriteByte(')')
	}
	return b.String()
}

// settingsPP is SettingsParser.
type settingsPP int

const (
	settingSensitive settingsPP = iota
	settingInsensitive
	settingStrict
	settingLenient
)

func (s settingsPP) format(*printCtx, *[]uint16) bool { return true }
func (s settingsPP) parse(c *parseCtx, _ []uint16, pos int) int {
	switch s {
	case settingSensitive:
		c.caseSensitive = true
	case settingInsensitive:
		c.caseSensitive = false
	case settingStrict:
		c.strict = true
	case settingLenient:
		c.strict = false
	}
	return pos
}
func (s settingsPP) String() string {
	return []string{"ParseCaseSensitive(true)", "ParseCaseSensitive(false)", "ParseStrict(true)", "ParseStrict(false)"}[s]
}

// charLitPP is CharLiteralPrinterParser.
type charLitPP uint16

func (l charLitPP) format(_ *printCtx, buf *[]uint16) bool {
	*buf = append(*buf, uint16(l))
	return true
}
func (l charLitPP) parse(c *parseCtx, text []uint16, pos int) int {
	if pos == len(text) {
		return ^pos
	}
	ch := text[pos]
	if ch != uint16(l) {
		if c.caseSensitive || (toUpperUnit(ch) != toUpperUnit(uint16(l)) && toLowerUnit(ch) != toLowerUnit(uint16(l))) {
			return ^pos
		}
	}
	return pos + 1
}
func (l charLitPP) String() string {
	if l == '\'' {
		return "''"
	}
	return "'" + fromUnits([]uint16{uint16(l)}) + "'"
}

// strLitPP is StringLiteralPrinterParser.
type strLitPP []uint16

func (l strLitPP) format(_ *printCtx, buf *[]uint16) bool {
	*buf = append(*buf, l...)
	return true
}
func (l strLitPP) parse(c *parseCtx, text []uint16, pos int) int {
	if !c.subSequenceEquals(text, pos, l, 0, len(l)) {
		return ^pos
	}
	return pos + len(l)
}
func (l strLitPP) String() string {
	return "'" + strings.ReplaceAll(fromUnits(l), "'", "''") + "'"
}

// Number printer-parser kinds.
const (
	numPlain = iota
	numReduced
	numNanos
)

var exceedPoints = []int64{0, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000, 1000000000, 10000000000}

// numberPP is NumberPrinterParser, ReducedPrinterParser and
// NanosPrinterParser.
type numberPP struct {
	field      *ChronoField
	minW, maxW int
	sign       int
	subsequent int
	kind       int
	// reduced
	baseValue int64
	baseDate  *LocalDate
	// nanos
	decimalPoint bool
}

func (p *numberPP) withFixedWidth() *numberPP {
	if p.subsequent == -1 {
		return p
	}
	q := *p
	q.subsequent = -1
	return &q
}

func (p *numberPP) withSubsequentWidth(w int) *numberPP {
	q := *p
	q.subsequent = p.subsequent + w
	return &q
}

func stringSize(x int64) int {
	d := 1
	if x >= 0 {
		d = 0
		x = -x
	}
	p := int64(-10)
	for i := 1; i < 19; i++ {
		if x > p {
			return i + d
		}
		p *= 10
	}
	return 19 + d
}

func (p *numberPP) format(c *printCtx, buf *[]uint16) bool {
	if p.kind == numNanos {
		return p.formatNanos(c, buf)
	}
	value, ok := c.fieldValue(p.field)
	if !ok {
		return false
	}
	if p.kind == numReduced {
		abs := value
		if abs < 0 {
			abs = -abs
		}
		base := p.baseValue
		if p.baseDate != nil {
			base = int64(p.baseDate.Get(p.field))
		}
		if value >= base && value < base+exceedPoints[p.minW] {
			value = abs % exceedPoints[p.minW]
		} else {
			value = abs % exceedPoints[p.maxW]
		}
	}
	size := stringSize(value)
	if value < 0 {
		size--
	}
	if size > p.maxW {
		panic(NewDateTimeException("Field " + p.field.text + " cannot be printed as the value " + LongToString(value) + " exceeds the maximum print width of " + strconv.Itoa(p.maxW)))
	}
	if value >= 0 {
		switch p.sign {
		case signExceedsPad:
			if p.minW < 19 && size > p.minW {
				*buf = append(*buf, '+')
			}
		case signAlways:
			*buf = append(*buf, '+')
		}
	} else {
		switch p.sign {
		case signNormal, signExceedsPad, signAlways:
			*buf = append(*buf, '-')
		case signNotNegative:
			panic(NewDateTimeException("Field " + p.field.text + " cannot be printed as the value " + LongToString(value) + " cannot be negative according to the SignStyle"))
		}
	}
	for i := 0; i < p.minW-size; i++ {
		*buf = append(*buf, '0')
	}
	s := strconv.FormatUint(uint64(value), 10)
	if value < 0 {
		s = strconv.FormatUint(uint64(-value), 10)
	}
	appendASCII(buf, s)
	return true
}

var tens = []int64{1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000}

func (p *numberPP) formatNanos(c *printCtx, buf *[]uint16) bool {
	value, ok := c.fieldValue(p.field)
	if !ok {
		return false
	}
	val := int64(p.field.checkValidIntValue(value))
	size := 10
	for i, q := 1, int64(10); i < 10; i, q = i+1, q*10 {
		if val < q {
			size = i
			break
		}
	}
	if val == 0 || size < 10-p.maxW {
		width := p.maxW
		if val == 0 {
			width = p.minW
		}
		if width > 0 {
			if p.decimalPoint {
				*buf = append(*buf, '.')
			}
			for i := 0; i < width; i++ {
				*buf = append(*buf, '0')
			}
		}
		return true
	}
	if p.decimalPoint {
		*buf = append(*buf, '.')
	}
	for i := 9 - size; i > 0; i-- {
		*buf = append(*buf, '0')
	}
	if p.maxW < 9 {
		val /= tens[9-p.maxW]
	}
	for i := p.maxW; i > p.minW; i-- {
		if val%10 != 0 {
			break
		}
		val /= 10
	}
	appendASCII(buf, strconv.FormatInt(val, 10))
	return true
}

func (p *numberPP) isFixedWidth(c *parseCtx) bool {
	switch p.kind {
	case numReduced:
		if !c.strict {
			return false
		}
	case numNanos:
		return c.strict && p.minW == p.maxW && !p.decimalPoint
	}
	return p.subsequent == -1 || (p.subsequent > 0 && p.minW == p.maxW && p.sign == signNotNegative)
}

func isDigitU(ch uint16) bool { return ch >= '0' && ch <= '9' }

func (p *numberPP) parse(c *parseCtx, text []uint16, position int) int {
	if p.kind == numNanos {
		return p.parseNanos(c, text, position)
	}
	length := len(text)
	if position == length {
		return ^position
	}
	sign := text[position]
	negative, positive := false, false
	switch sign {
	case '+':
		if !signParse(p.sign, true, c.strict, p.minW == p.maxW) {
			return ^position
		}
		positive = true
		position++
	case '-':
		if !signParse(p.sign, false, c.strict, p.minW == p.maxW) {
			return ^position
		}
		negative = true
		position++
	default:
		if p.sign == signAlways && c.strict {
			return ^position
		}
	}
	fixed := c.strict || p.isFixedWidth(c)
	effMin := 1
	if fixed {
		effMin = p.minW
	}
	minEndPos := position + effMin
	if minEndPos > length {
		return ^position
	}
	effMax := 9
	if fixed {
		effMax = p.maxW
	}
	effMax += max(p.subsequent, 0)
	var total int64
	var totalBig *big.Int
	pos := position
	for pass := 0; pass < 2; pass++ {
		maxEndPos := min(pos+effMax, length)
		for pos < maxEndPos {
			ch := text[pos]
			pos++
			if !isDigitU(ch) {
				pos--
				if pos < minEndPos {
					return ^position
				}
				break
			}
			digit := int64(ch - '0')
			if pos-position > 18 {
				if totalBig == nil {
					totalBig = big.NewInt(total)
				}
				totalBig.Mul(totalBig, big.NewInt(10))
				totalBig.Add(totalBig, big.NewInt(digit))
			} else {
				total = total*10 + digit
			}
		}
		if p.subsequent > 0 && pass == 0 {
			parseLen := pos - position
			effMax = max(effMin, parseLen-p.subsequent)
			pos = position
			total = 0
			totalBig = nil
		} else {
			break
		}
	}
	if negative {
		if totalBig != nil {
			if totalBig.Sign() == 0 && c.strict {
				return ^(position - 1)
			}
			totalBig.Neg(totalBig)
		} else {
			if total == 0 && c.strict {
				return ^(position - 1)
			}
			total = -total
		}
	} else if p.sign == signExceedsPad && c.strict {
		parseLen := pos - position
		if positive {
			if parseLen <= p.minW {
				return ^(position - 1)
			}
		} else if parseLen > p.minW {
			return ^position
		}
	}
	if totalBig != nil {
		if totalBig.BitLen() > 63 {
			totalBig.Quo(totalBig, big.NewInt(10))
			pos--
		}
		return p.setValue(c, totalBig.Int64(), position, pos)
	}
	return p.setValue(c, total, position, pos)
}

func (p *numberPP) setValue(c *parseCtx, value int64, errPos, succPos int) int {
	if p.kind == numReduced {
		base := p.baseValue
		if p.baseDate != nil {
			base = int64(p.baseDate.Get(p.field))
		}
		if succPos-errPos == p.minW && value >= 0 {
			rng := exceedPoints[p.minW]
			lastPart := base % rng
			basePart := base - lastPart
			if base > 0 {
				value = basePart + value
			} else {
				value = basePart - value
			}
			if value < base {
				value += rng
			}
		}
	}
	return c.setParsedField(p.field, value, errPos, succPos)
}

func (p *numberPP) parseNanos(c *parseCtx, text []uint16, position int) int {
	fixed := c.strict || p.isFixedWidth(c)
	effMin, effMax := 0, 9
	if fixed {
		effMin, effMax = p.minW, p.maxW
	}
	length := len(text)
	if position == length {
		if effMin > 0 {
			return ^position
		}
		return position
	}
	if p.decimalPoint {
		if text[position] != '.' {
			if effMin > 0 {
				return ^position
			}
			return position
		}
		position++
	}
	minEndPos := position + effMin
	if minEndPos > length {
		return ^position
	}
	maxEndPos := min(position+effMax, length)
	total := int64(0)
	pos := position
	for pos < maxEndPos {
		ch := text[pos]
		if !isDigitU(ch) {
			if pos < minEndPos {
				return ^position
			}
			break
		}
		pos++
		total = total*10 + int64(ch-'0')
	}
	for i := 9 - (pos - position); i > 0; i-- {
		total *= 10
	}
	return c.setParsedField(p.field, total, position, pos)
}

func (p *numberPP) String() string {
	switch p.kind {
	case numReduced:
		base := LongToString(p.baseValue)
		if p.baseDate != nil {
			base = p.baseDate.ToString()
		}
		return "ReducedValue(" + p.field.text + "," + strconv.Itoa(p.minW) + "," + strconv.Itoa(p.maxW) + "," + base + ")"
	case numNanos:
		dp := ""
		if p.decimalPoint {
			dp = ",DecimalPoint"
		}
		return "Fraction(" + p.field.text + "," + strconv.Itoa(p.minW) + "," + strconv.Itoa(p.maxW) + dp + ")"
	}
	if p.minW == 1 && p.maxW == 19 && p.sign == signNormal {
		return "Value(" + p.field.text + ")"
	}
	if p.minW == p.maxW && p.sign == signNotNegative {
		return "Value(" + p.field.text + "," + strconv.Itoa(p.minW) + ")"
	}
	return "Value(" + p.field.text + "," + strconv.Itoa(p.minW) + "," + strconv.Itoa(p.maxW) + "," + signNames[p.sign] + ")"
}

// textPP is TextPrinterParser for the English texts.
type textPP struct {
	field *ChronoField
	style int
}

var quarterNames = []string{"1st quarter", "2nd quarter", "3rd quarter", "4th quarter"}

// textFor is DateTimeTextProvider.getText in English: "" when the field
// has no text for the value.
func textFor(f *ChronoField, value int64, style int) string {
	full := style == styleFull || style == styleFullStandalone
	short := style == styleShort || style == styleShortStandalone
	switch f {
	case fieldMonthOfYear:
		if value < 1 || value > 12 {
			return ""
		}
		n := monthNames[value-1]
		switch {
		case full:
			return n
		case short:
			return n[:3]
		}
		return n[:1]
	case fieldDayOfWeek:
		if value < 1 || value > 7 {
			return ""
		}
		n := dayNames[value-1]
		switch {
		case full:
			return n
		case short:
			return n[:3]
		}
		return n[:1]
	case fieldAmPmOfDay:
		switch value {
		case 0:
			return "AM"
		case 1:
			return "PM"
		}
	case fieldQuarterOfYear:
		if value < 1 || value > 4 {
			return ""
		}
		switch {
		case full:
			return quarterNames[value-1]
		case short:
			return "Q" + strconv.FormatInt(value, 10)
		}
		return strconv.FormatInt(value, 10)
	}
	return ""
}

// textEntry is a parsable text and its value.
type textEntry struct {
	text  string
	value int64
}

// textsFor is the LocaleStore's parsable list for a style, longest
// first; a text several values share keeps the last of them.
func textsFor(f *ChronoField, style int) []textEntry {
	var lo, hi int64
	switch f {
	case fieldMonthOfYear:
		lo, hi = 1, 12
	case fieldDayOfWeek:
		lo, hi = 1, 7
	case fieldAmPmOfDay:
		lo, hi = 0, 1
	case fieldQuarterOfYear:
		lo, hi = 1, 4
	}
	byText := map[string]int64{}
	var order []string
	for v := lo; v <= hi; v++ {
		t := textFor(f, v, style)
		if _, ok := byText[t]; !ok {
			order = append(order, t)
		}
		byText[t] = v
	}
	out := make([]textEntry, 0, len(order))
	for _, t := range order {
		out = append(out, textEntry{t, byText[t]})
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].text) > len(out[j].text) })
	return out
}

func (p *textPP) format(c *printCtx, buf *[]uint16) bool {
	value, ok := c.fieldValue(p.field)
	if !ok {
		return false
	}
	t := textFor(p.field, value, p.style)
	if t == "" {
		return (&numberPP{field: p.field, minW: 1, maxW: 19, sign: signNormal}).format(c, buf)
	}
	appendASCII(buf, t)
	return true
}

func (p *textPP) parse(c *parseCtx, text []uint16, position int) int {
	if c.strict {
		for _, e := range textsFor(p.field, p.style) {
			u := units(e.text)
			if c.subSequenceEquals(u, 0, text, position, len(u)) {
				return c.setParsedField(p.field, e.value, position, position+len(u))
			}
		}
		return ^position
	}
	panic(NewUnsupportedOperationException("jago: lenient text parsing is not modelled"))
}

func (p *textPP) String() string {
	if p.style == styleFull {
		return "Text(" + p.field.text + ")"
	}
	return "Text(" + p.field.text + "," + styleNames[p.style] + ")"
}

// offsetPatterns is OffsetIdPrinterParser.PATTERNS.
var offsetPatterns = []string{
	"+HH", "+HHmm", "+HH:mm", "+HHMM", "+HH:MM", "+HHMMss", "+HH:MM:ss", "+HHMMSS", "+HH:MM:SS", "+HHmmss", "+HH:mm:ss",
	"+H", "+Hmm", "+H:mm", "+HMM", "+H:MM", "+HMMss", "+H:MM:ss", "+HMMSS", "+H:MM:SS", "+Hmmss", "+H:mm:ss",
}

// offsetIdPP is OffsetIdPrinterParser.
type offsetIdPP struct {
	typ, style   int
	noOffsetText string
}

func newOffsetIdPP(pattern, noOffsetText string) *offsetIdPP {
	for i, p := range offsetPatterns {
		if p == pattern {
			return &offsetIdPP{i, i % 11, noOffsetText}
		}
	}
	panic(NewIllegalArgumentException("Invalid zone offset pattern: " + pattern))
}

var (
	offsetIdZ    = newOffsetIdPP("+HH:MM:ss", "Z")
	offsetIdZero = newOffsetIdPP("+HH:MM:ss", "0")
)

func (p *offsetIdPP) paddedHour() bool { return p.typ < 11 }
func (p *offsetIdPP) colon() bool      { return p.style > 0 && p.style%2 == 0 }

func zeroPad2(buf *[]uint16, colon bool, v int32) {
	if colon {
		*buf = append(*buf, ':')
	}
	*buf = append(*buf, uint16(v/10+'0'), uint16(v%10+'0'))
}

func (p *offsetIdPP) format(c *printCtx, buf *[]uint16) bool {
	secs, ok := c.fieldValue(fieldOffsetSeconds)
	if !ok {
		return false
	}
	total := MathToIntExact(secs)
	if total == 0 {
		appendASCII(buf, p.noOffsetText)
		return true
	}
	abs := func(v int32) int32 {
		if v < 0 {
			return -v
		}
		return v
	}
	absHours := abs((total / 3600) % 100)
	absMinutes := abs((total / 60) % 60)
	absSeconds := abs(total % 60)
	bufPos := len(*buf)
	output := absHours
	if total < 0 {
		*buf = append(*buf, '-')
	} else {
		*buf = append(*buf, '+')
	}
	if p.paddedHour() || absHours >= 10 {
		zeroPad2(buf, false, absHours)
	} else {
		*buf = append(*buf, uint16(absHours+'0'))
	}
	st := p.style
	if (st >= 3 && st <= 8) || (st >= 9 && absSeconds > 0) || (st >= 1 && absMinutes > 0) {
		zeroPad2(buf, p.colon(), absMinutes)
		output += absMinutes
		if st == 7 || st == 8 || (st >= 5 && absSeconds > 0) {
			zeroPad2(buf, p.colon(), absSeconds)
			output += absSeconds
		}
	}
	if output == 0 {
		*buf = (*buf)[:bufPos]
		appendASCII(buf, p.noOffsetText)
	}
	return true
}

func (p *offsetIdPP) parse(c *parseCtx, text []uint16, position int) int {
	length := len(text)
	noOff := units(p.noOffsetText)
	if len(noOff) == 0 {
		if position == length {
			return c.setParsedField(fieldOffsetSeconds, 0, position, position)
		}
	} else {
		if position == length {
			return ^position
		}
		if c.subSequenceEquals(text, position, noOff, 0, len(noOff)) {
			return c.setParsedField(fieldOffsetSeconds, 0, position, position+len(noOff))
		}
	}
	sign := text[position]
	if sign == '+' || sign == '-' {
		negative := int64(1)
		if sign == '-' {
			negative = -1
		}
		isColon := p.colon()
		padded := p.paddedHour()
		a := []int{position + 1, 0, 0, 0}
		parseType := p.typ
		if !c.strict {
			if padded {
				if isColon || (parseType == 0 && length > position+3 && text[position+3] == ':') {
					isColon = true
					parseType = 10
				} else {
					parseType = 9
				}
			} else {
				if isColon || (parseType == 11 && length > position+3 && (text[position+2] == ':' || text[position+3] == ':')) {
					isColon = true
					parseType = 21
				} else {
					parseType = 20
				}
			}
		}
		switch parseType {
		case 0, 11:
			offsetParseHour(text, padded, a)
		case 1, 2, 13:
			offsetParseHour(text, padded, a)
			offsetParseMandatory(text, isColon, 2, false, a)
		case 3, 4, 15:
			offsetParseHour(text, padded, a)
			offsetParseMandatory(text, isColon, 2, true, a)
		case 5, 6, 17:
			offsetParseHour(text, padded, a)
			offsetParseMandatory(text, isColon, 2, true, a)
			offsetParseMandatory(text, isColon, 3, false, a)
		case 7, 8, 19:
			offsetParseHour(text, padded, a)
			offsetParseMandatory(text, isColon, 2, true, a)
			offsetParseMandatory(text, isColon, 3, true, a)
		case 9, 10, 21:
			offsetParseHour(text, padded, a)
			if offsetParseDigits(text, isColon, 2, a) {
				offsetParseDigits(text, isColon, 3, a)
			}
		case 12:
			offsetParseVariable(text, 1, 4, a)
		case 14:
			offsetParseVariable(text, 3, 4, a)
		case 16:
			offsetParseVariable(text, 3, 6, a)
		case 18:
			offsetParseVariable(text, 5, 6, a)
		case 20:
			offsetParseVariable(text, 1, 6, a)
		}
		if a[0] > 0 {
			if a[1] > 23 || a[2] > 59 || a[3] > 59 {
				panic(NewDateTimeException("Value out of range: Hour[0-23], Minute[0-59], Second[0-59]"))
			}
			secs := negative * (int64(a[1])*3600 + int64(a[2])*60 + int64(a[3]))
			return c.setParsedField(fieldOffsetSeconds, secs, position, a[0])
		}
	}
	if len(noOff) == 0 {
		return c.setParsedField(fieldOffsetSeconds, 0, position, position)
	}
	return ^position
}

func offsetParseHour(text []uint16, padded bool, a []int) {
	if padded {
		if !offsetParseDigits(text, false, 1, a) {
			a[0] = ^a[0]
		}
	} else {
		offsetParseVariable(text, 1, 2, a)
	}
}

func offsetParseMandatory(text []uint16, isColon bool, idx int, mandatory bool, a []int) {
	if !offsetParseDigits(text, isColon, idx, a) && mandatory {
		a[0] = ^a[0]
	}
}

func offsetParseDigits(text []uint16, isColon bool, idx int, a []int) bool {
	pos := a[0]
	if pos < 0 {
		return true
	}
	if isColon && idx != 1 {
		if pos+1 > len(text) || text[pos] != ':' {
			return false
		}
		pos++
	}
	if pos+2 > len(text) {
		return false
	}
	c1, c2 := text[pos], text[pos+1]
	pos += 2
	if !isDigitU(c1) || !isDigitU(c2) {
		return false
	}
	v := int(c1-'0')*10 + int(c2-'0')
	if v > 59 {
		return false
	}
	a[idx] = v
	a[0] = pos
	return true
}

func offsetParseVariable(text []uint16, minD, maxD int, a []int) {
	pos := a[0]
	var ch []int
	for i := 0; i < maxD; i++ {
		if pos+1 > len(text) {
			break
		}
		c := text[pos]
		pos++
		if !isDigitU(c) {
			pos--
			break
		}
		ch = append(ch, int(c-'0'))
	}
	if len(ch) < minD {
		a[0] = ^a[0]
		return
	}
	switch len(ch) {
	case 1:
		a[1] = ch[0]
	case 2:
		a[1] = ch[0]*10 + ch[1]
	case 3:
		a[1] = ch[0]
		a[2] = ch[1]*10 + ch[2]
	case 4:
		a[1] = ch[0]*10 + ch[1]
		a[2] = ch[2]*10 + ch[3]
	case 5:
		a[1] = ch[0]
		a[2] = ch[1]*10 + ch[2]
		a[3] = ch[3]*10 + ch[4]
	case 6:
		a[1] = ch[0]*10 + ch[1]
		a[2] = ch[2]*10 + ch[3]
		a[3] = ch[4]*10 + ch[5]
	}
	a[0] = pos
}

func (p *offsetIdPP) String() string {
	return "Offset(" + offsetPatterns[p.typ] + ",'" + strings.ReplaceAll(p.noOffsetText, "'", "''") + "')"
}

// instantPP is InstantPrinterParser.
type instantPP struct{ fractionalDigits int }

const (
	secondsPer10000Years = 146097 * 25 * 86400
	seconds0000To1970    = (146097*5 - (30*365 + 7)) * 86400
)

// isoInstantPrint is ISO_INSTANT's printing of epoch seconds and nanos.
func isoInstantPrint(buf []uint16, inSec int64, inNano int32) []uint16 {
	p := &instantPP{-2}
	b := buf
	p.print(&b, inSec, inNano)
	return b
}

func (p *instantPP) format(c *printCtx, buf *[]uint16) bool {
	inSecs, ok := c.fieldValue(fieldInstantSeconds)
	var inNanos int64
	if fieldSupported(c.temporal, fieldNanoOfSecond) {
		inNanos = fieldGetLong(c.temporal, fieldNanoOfSecond)
	}
	if !ok {
		return false
	}
	p.print(buf, inSecs, fieldNanoOfSecond.checkValidIntValue(inNanos))
	return true
}

func (p *instantPP) print(buf *[]uint16, inSec int64, inNano int32) {
	if inSec >= -seconds0000To1970 {
		zeroSecs := inSec - secondsPer10000Years + seconds0000To1970
		hi := floorDiv(zeroSecs, secondsPer10000Years) + 1
		lo := floorMod(zeroSecs, secondsPer10000Years)
		ldt := LocalDateTimeOfEpochSecond(lo-seconds0000To1970, 0, zoneUTC)
		if hi > 0 {
			*buf = append(*buf, '+')
			appendASCII(buf, strconv.FormatInt(hi, 10))
		}
		*buf = append(*buf, units(ldt.ToString())...)
		if ldt.time.second == 0 {
			appendASCII(buf, ":00")
		}
	} else {
		zeroSecs := inSec + seconds0000To1970
		hi := zeroSecs / secondsPer10000Years
		lo := zeroSecs % secondsPer10000Years
		ldt := LocalDateTimeOfEpochSecond(lo-seconds0000To1970, 0, zoneUTC)
		pos := len(*buf)
		*buf = append(*buf, units(ldt.ToString())...)
		if ldt.time.second == 0 {
			appendASCII(buf, ":00")
		}
		if hi < 0 {
			var ins []uint16
			switch {
			case ldt.date.year == -10_000:
				ins = units(strconv.FormatInt(hi-1, 10))
				*buf = append((*buf)[:pos], append(ins, (*buf)[pos+2:]...)...)
			case lo == 0:
				ins = units(strconv.FormatInt(hi, 10))
				*buf = append((*buf)[:pos], append(ins, (*buf)[pos:]...)...)
			default:
				h := hi
				if h < 0 {
					h = -h
				}
				ins = units(strconv.FormatInt(h, 10))
				*buf = append((*buf)[:pos+1], append(ins, (*buf)[pos+1:]...)...)
			}
		}
	}
	fd := p.fractionalDigits
	if (fd < 0 && inNano > 0) || fd > 0 {
		*buf = append(*buf, '.')
		div := int32(100_000_000)
		for i := 0; (fd == -1 && inNano > 0) || (fd == -2 && (inNano > 0 || i%3 != 0)) || i < fd; i++ {
			digit := inNano / div
			*buf = append(*buf, uint16(digit+'0'))
			inNano -= digit * div
			div /= 10
		}
	}
	*buf = append(*buf, 'Z')
}

func (p *instantPP) parse(c *parseCtx, text []uint16, position int) int {
	minD, maxD := 0, 9
	if p.fractionalDigits >= 0 {
		minD, maxD = p.fractionalDigits, p.fractionalDigits
	}
	b := newBuilder()
	b.appendFormatter(isoLocalDate)
	b.appendLiteral('T')
	b.appendValueW(fieldHourOfDay, 2)
	b.appendLiteral(':')
	b.appendValueW(fieldMinuteOfHour, 2)
	b.appendLiteral(':')
	b.appendValueW(fieldSecondOfMinute, 2)
	b.appendFraction(fieldNanoOfSecond, minD, maxD, true)
	b.appendInternal(offsetIdZ)
	parser := b.toComposite()
	nc := c.copy()
	pos := parser.parse(nc, text, position)
	if pos < 0 {
		return pos
	}
	get := func(f *ChronoField) int64 { v, _ := nc.getParsed(f); return v }
	yearParsed := get(fieldYear)
	month, day := int32(get(fieldMonthOfYear)), int32(get(fieldDayOfMonth))
	hour, mins := int32(get(fieldHourOfDay)), int32(get(fieldMinuteOfHour))
	sec, nano := int32(get(fieldSecondOfMinute)), int32(get(fieldNanoOfSecond))
	offset := int32(get(fieldOffsetSeconds))
	days := int64(0)
	if hour == 24 && mins == 0 && sec == 0 && nano == 0 {
		hour, days = 0, 1
	} else if hour == 23 && mins == 59 && sec == 60 {
		c.cur().leapSecond = true
		sec = 59
	}
	year := int32(yearParsed) % 10_000
	var instantSecs int64
	failed := func() (bad bool) {
		defer func() {
			if r := recover(); r != nil {
				if Caught(r) == nil {
					panic(r)
				}
				bad = true
			}
		}()
		ldt := LocalDateTimeOf(year, month, day, hour, mins, sec, 0).PlusDays(days)
		instantSecs = ldt.ToEpochSecond(ZoneOffsetOfTotalSeconds(offset))
		instantSecs += MathMultiplyExactLong(yearParsed/10_000, secondsPer10000Years)
		return false
	}()
	if failed {
		return ^position
	}
	succ := c.setParsedField(fieldInstantSeconds, instantSecs, position, pos)
	return c.setParsedField(fieldNanoOfSecond, int64(nano), position, succ)
}

func (p *instantPP) String() string { return "Instant()" }

// zoneIdPP is ZoneIdPrinterParser for appendZoneRegionId.
type zoneIdPP struct{ description string }

func (p *zoneIdPP) format(c *printCtx, buf *[]uint16) bool {
	var z *ZoneOffset
	if zd, ok := c.temporal.(*ZonedDateTime); ok && !zd.zone.isOffset() {
		z = zd.zone
	}
	if z == nil {
		if c.optional == 0 {
			panic(NewDateTimeException("Unable to extract ZoneRegionId() from temporal " + Str(c.temporal)))
		}
		return false
	}
	appendASCII(buf, z.GetId())
	return true
}

func (p *zoneIdPP) parse(c *parseCtx, text []uint16, position int) int {
	length := len(text)
	if position == length {
		return ^position
	}
	next := text[position]
	if next == '+' || next == '-' {
		return zoneParseOffsetBased(c, text, position, position, offsetIdZ)
	} else if length >= position+2 {
		nn := text[position+1]
		if c.charEquals(next, 'U') && c.charEquals(nn, 'T') {
			if length >= position+3 && c.charEquals(text[position+2], 'C') {
				if length == position+3 || c.charEquals(text[position+3], '+') || c.charEquals(text[position+3], '-') {
					return zoneParseOffsetBased(c, text, position, position+3, offsetIdZero)
				}
			} else {
				return zoneParseOffsetBased(c, text, position, position+2, offsetIdZero)
			}
		} else if c.charEquals(next, 'G') && length >= position+3 && c.charEquals(nn, 'M') && c.charEquals(text[position+2], 'T') {
			if length >= position+4 && c.charEquals(text[position+3], '0') {
				c.cur().zone = ZoneIdOf("GMT0")
				return position + 4
			}
			return zoneParseOffsetBased(c, text, position, position+3, offsetIdZero)
		}
	}
	node, end := zoneTree().match(text, position)
	if node == nil || node.value == "" {
		if c.charEquals(next, 'Z') {
			c.cur().zone = zoneUTC
			return position + 1
		}
		return ^position
	}
	c.cur().zone = ZoneIdOf(node.value)
	return end
}

func zoneParseOffsetBased(c *parseCtx, text []uint16, prefixPos, position int, parser *offsetIdPP) int {
	prefix := strings.ToUpper(fromUnits(text[prefixPos:position]))
	if position >= len(text) {
		c.cur().zone = ZoneIdOf(prefix)
		return position
	}
	if text[position] == '0' || c.charEquals(text[position], 'Z') {
		c.cur().zone = ZoneIdOf(prefix)
		return position
	}
	nc := c.copy()
	endPos := parser.parse(nc, text, position)
	if endPos < 0 {
		if parser == offsetIdZ {
			return ^prefixPos
		}
		c.cur().zone = ZoneIdOf(prefix)
		return position
	}
	v, _ := nc.getParsed(fieldOffsetSeconds)
	if tryDateTime(func() {
		off := ZoneOffsetOfTotalSeconds(int32(v))
		if prefix == "" {
			c.cur().zone = off
		} else if off.seconds == 0 {
			c.cur().zone = &ZoneOffset{region: prefix}
		} else {
			c.cur().zone = &ZoneOffset{seconds: off.seconds, region: prefix + off.ToString()}
		}
	}) != nil {
		return ^prefixPos
	}
	return endPos
}

func (p *zoneIdPP) String() string { return p.description }

// prefixTree is DateTimeFormatterBuilder.PrefixTree (case-sensitive)
// over the JDK's region zone ids.
type prefixTree struct {
	key, value string
	c0         uint16
	child      *prefixTree
	sibling    *prefixTree
}

var zoneTreeCache *prefixTree

func zoneTree() *prefixTree {
	if zoneTreeCache == nil {
		t := &prefixTree{c0: 0xffff}
		var ids []string
		for id := range zoneIDsVerified {
			ids = append(ids, id)
		}
		for id := range zoneIDsJDKOnly {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			t.add(id, id)
		}
		zoneTreeCache = t
	}
	return zoneTreeCache
}

func newPrefixNode(k, v string, child *prefixTree) *prefixTree {
	n := &prefixTree{key: k, value: v, child: child, c0: 0xffff}
	if k != "" {
		n.c0 = uint16(k[0])
	}
	return n
}

func (t *prefixTree) add(k, v string) {
	pl := 0
	for pl < len(k) && pl < len(t.key) && k[pl] == t.key[pl] {
		pl++
	}
	if pl == len(t.key) {
		if pl < len(k) {
			sub := k[pl:]
			for c := t.child; c != nil; c = c.sibling {
				if c.c0 == uint16(sub[0]) {
					c.add(sub, v)
					return
				}
			}
			c := newPrefixNode(sub, v, nil)
			c.sibling = t.child
			t.child = c
			return
		}
		t.value = v
		return
	}
	n1 := newPrefixNode(t.key[pl:], t.value, t.child)
	t.key = k[:pl]
	t.child = n1
	if pl < len(k) {
		n1.sibling = newPrefixNode(k[pl:], v, nil)
		t.value = ""
	} else {
		t.value = v
	}
}

// match is PrefixTree.match(text, ParsePosition): the node reached and
// the position after it, or nil.
func (t *prefixTree) match(text []uint16, off int) (*prefixTree, int) {
	if !t.prefixOf(text, off) {
		return nil, off
	}
	off += len(t.key)
	if t.child != nil && off != len(text) {
		for c := t.child; c != nil; c = c.sibling {
			if c.c0 == text[off] {
				if found, end := c.match(text, off); found != nil {
					return found, end
				}
				break
			}
		}
	}
	return t, off
}

func (t *prefixTree) prefixOf(text []uint16, off int) bool {
	if len(t.key) > len(text)-off {
		return false
	}
	for i := 0; i < len(t.key); i++ {
		if uint16(t.key[i]) != text[off+i] {
			return false
		}
	}
	return true
}

// dtfBuilder is DateTimeFormatterBuilder.
type dtfBuilder struct{ levels []*bLevel }

type bLevel struct {
	pps              []dtpp
	optional         bool
	valueParserIndex int
}

func newBuilder() *dtfBuilder {
	return &dtfBuilder{levels: []*bLevel{{valueParserIndex: -1}}}
}

func (b *dtfBuilder) active() *bLevel { return b.levels[len(b.levels)-1] }

func (b *dtfBuilder) appendInternal(pp dtpp) int {
	a := b.active()
	a.pps = append(a.pps, pp)
	a.valueParserIndex = -1
	return len(a.pps) - 1
}

func (b *dtfBuilder) appendValuePP(pp *numberPP) {
	a := b.active()
	if a.valueParserIndex >= 0 {
		idx := a.valueParserIndex
		base := a.pps[idx].(*numberPP)
		if pp.minW == pp.maxW && pp.sign == signNotNegative {
			base = base.withSubsequentWidth(pp.maxW)
			b.appendInternal(pp.withFixedWidth())
			a.valueParserIndex = idx
		} else {
			base = base.withFixedWidth()
			a.valueParserIndex = b.appendInternal(pp)
		}
		a.pps[idx] = base
		return
	}
	a.valueParserIndex = b.appendInternal(pp)
}

func (b *dtfBuilder) appendValue(f *ChronoField) {
	b.appendValuePP(&numberPP{field: f, minW: 1, maxW: 19, sign: signNormal})
}

func (b *dtfBuilder) appendValueW(f *ChronoField, w int) {
	if w < 1 || w > 19 {
		panic(NewIllegalArgumentException("The width must be from 1 to 19 inclusive but was " + strconv.Itoa(w)))
	}
	b.appendValuePP(&numberPP{field: f, minW: w, maxW: w, sign: signNotNegative})
}

func (b *dtfBuilder) appendValueFull(f *ChronoField, minW, maxW, sign int) {
	if minW == maxW && sign == signNotNegative {
		b.appendValueW(f, maxW)
		return
	}
	if minW < 1 || minW > 19 {
		panic(NewIllegalArgumentException("The minimum width must be from 1 to 19 inclusive but was " + strconv.Itoa(minW)))
	}
	if maxW < 1 || maxW > 19 {
		panic(NewIllegalArgumentException("The maximum width must be from 1 to 19 inclusive but was " + strconv.Itoa(maxW)))
	}
	if maxW < minW {
		panic(NewIllegalArgumentException("The maximum width must exceed or equal the minimum width but " + strconv.Itoa(maxW) + " < " + strconv.Itoa(minW)))
	}
	b.appendValuePP(&numberPP{field: f, minW: minW, maxW: maxW, sign: sign})
}

func (b *dtfBuilder) appendValueReduced(f *ChronoField, w, maxW int, baseDate *LocalDate) {
	b.appendValuePP(&numberPP{field: f, minW: w, maxW: maxW, sign: signNotNegative, kind: numReduced, baseDate: baseDate})
}

func (b *dtfBuilder) appendFraction(f *ChronoField, minW, maxW int, dp bool) {
	if minW < 0 || minW > 9 {
		panic(NewIllegalArgumentException("Minimum width must be from 0 to 9 inclusive but was " + strconv.Itoa(minW)))
	}
	if maxW < 1 || maxW > 9 {
		panic(NewIllegalArgumentException("Maximum width must be from 1 to 9 inclusive but was " + strconv.Itoa(maxW)))
	}
	if maxW < minW {
		panic(NewIllegalArgumentException("Maximum width must exceed or equal the minimum width but " + strconv.Itoa(maxW) + " < " + strconv.Itoa(minW)))
	}
	pp := &numberPP{field: f, minW: minW, maxW: maxW, sign: signNotNegative, kind: numNanos, decimalPoint: dp}
	if minW == maxW && !dp {
		b.appendValuePP(pp)
	} else {
		b.appendInternal(pp)
	}
}

func (b *dtfBuilder) appendLiteral(c uint16) { b.appendInternal(charLitPP(c)) }

func (b *dtfBuilder) appendLiteralString(s []uint16) {
	switch len(s) {
	case 0:
	case 1:
		b.appendInternal(charLitPP(s[0]))
	default:
		b.appendInternal(strLitPP(s))
	}
}

func (b *dtfBuilder) appendFormatter(f *DateTimeFormatter) {
	b.appendInternal(&compositePP{pps: f.pp.pps, optional: false})
}

func (b *dtfBuilder) optionalStart() {
	b.active().valueParserIndex = -1
	b.levels = append(b.levels, &bLevel{optional: true, valueParserIndex: -1})
}

func (b *dtfBuilder) optionalEnd() {
	if len(b.levels) == 1 {
		panic(NewIllegalStateException("Cannot call optionalEnd() as there was no previous call to optionalStart()"))
	}
	lvl := b.active()
	b.levels = b.levels[:len(b.levels)-1]
	if len(lvl.pps) > 0 {
		b.appendInternal(&compositePP{pps: lvl.pps, optional: lvl.optional})
	}
}

func (b *dtfBuilder) toComposite() *compositePP {
	for len(b.levels) > 1 {
		b.optionalEnd()
	}
	return &compositePP{pps: b.levels[0].pps}
}

func (b *dtfBuilder) toFormatter(resolver int) *DateTimeFormatter {
	return &DateTimeFormatter{pp: b.toComposite(), resolver: resolver}
}

// The ISO formatters.
var (
	isoLocalDate, isoLocalTime, isoLocalDateTime, isoDate, isoOffsetDateTime, isoZonedDateTime, isoInstant, basicIsoDate *DateTimeFormatter
)

func init() {
	b := newBuilder()
	b.appendValueFull(fieldYear, 4, 10, signExceedsPad)
	b.appendLiteral('-')
	b.appendValueW(fieldMonthOfYear, 2)
	b.appendLiteral('-')
	b.appendValueW(fieldDayOfMonth, 2)
	isoLocalDate = b.toFormatter(resolveStrict)

	b = newBuilder()
	b.appendValueW(fieldHourOfDay, 2)
	b.appendLiteral(':')
	b.appendValueW(fieldMinuteOfHour, 2)
	b.optionalStart()
	b.appendLiteral(':')
	b.appendValueW(fieldSecondOfMinute, 2)
	b.optionalStart()
	b.appendFraction(fieldNanoOfSecond, 0, 9, true)
	isoLocalTime = b.toFormatter(resolveStrict)

	b = newBuilder()
	b.appendInternal(settingInsensitive)
	b.appendFormatter(isoLocalDate)
	b.appendLiteral('T')
	b.appendFormatter(isoLocalTime)
	isoLocalDateTime = b.toFormatter(resolveStrict)

	b = newBuilder()
	b.appendInternal(settingInsensitive)
	b.appendFormatter(isoLocalDate)
	b.optionalStart()
	b.appendInternal(offsetIdZ)
	isoDate = b.toFormatter(resolveStrict)

	b = newBuilder()
	b.appendInternal(settingInsensitive)
	b.appendFormatter(isoLocalDateTime)
	b.appendInternal(settingLenient)
	b.appendInternal(offsetIdZ)
	b.appendInternal(settingStrict)
	isoOffsetDateTime = b.toFormatter(resolveStrict)

	b = newBuilder()
	b.appendFormatter(isoOffsetDateTime)
	b.optionalStart()
	b.appendLiteral('[')
	b.appendInternal(settingSensitive)
	b.appendInternal(&zoneIdPP{"ZoneRegionId()"})
	b.appendLiteral(']')
	isoZonedDateTime = b.toFormatter(resolveStrict)

	b = newBuilder()
	b.appendInternal(settingInsensitive)
	b.appendInternal(&instantPP{-2})
	isoInstant = b.toFormatter(resolveStrict)

	b = newBuilder()
	b.appendInternal(settingInsensitive)
	b.appendValueW(fieldYear, 4)
	b.appendValueW(fieldMonthOfYear, 2)
	b.appendValueW(fieldDayOfMonth, 2)
	b.optionalStart()
	b.appendInternal(settingLenient)
	b.appendInternal(newOffsetIdPP("+HHMMss", "Z"))
	b.appendInternal(settingStrict)
	basicIsoDate = b.toFormatter(resolveStrict)

	DateTimeFormatterISOLocalDate = isoLocalDate
	DateTimeFormatterISOLocalTime = isoLocalTime
	DateTimeFormatterISOLocalDateTime = isoLocalDateTime
	DateTimeFormatterISODate = isoDate
	DateTimeFormatterBasicISODate = basicIsoDate
}

// The DateTimeFormatter constants.
var (
	DateTimeFormatterISOLocalDate     *DateTimeFormatter
	DateTimeFormatterISOLocalTime     *DateTimeFormatter
	DateTimeFormatterISOLocalDateTime *DateTimeFormatter
	DateTimeFormatterISODate          *DateTimeFormatter
	DateTimeFormatterBasicISODate     *DateTimeFormatter
)

// patternFields is DateTimeFormatterBuilder.FIELD_MAP for the letters
// jago implements.
var patternFields = map[byte]*ChronoField{
	'u': fieldYear, 'y': fieldYearOfEra, 'D': fieldDayOfYear, 'M': fieldMonthOfYear, 'L': fieldMonthOfYear,
	'd': fieldDayOfMonth, 'Q': fieldQuarterOfYear, 'q': fieldQuarterOfYear, 'E': fieldDayOfWeek, 'a': fieldAmPmOfDay,
	'h': fieldClockHourAmPm, 'K': fieldHourOfAmPm, 'k': fieldClockHourDay, 'H': fieldHourOfDay, 'm': fieldMinuteOfHour,
	's': fieldSecondOfMinute, 'S': fieldNanoOfSecond, 'n': fieldNanoOfSecond,
}

var reducedBaseDate = &LocalDate{2000, 1, 1}

// DateTimeFormatterOfPattern is DateTimeFormatter.ofPattern(String).
func DateTimeFormatterOfPattern(pattern string) *DateTimeFormatter {
	if pattern == NullString {
		panic(NewNullPointerException("pattern"))
	}
	needEnglishDefault("DateTimeFormatter.ofPattern")
	b := newBuilder()
	u := units(pattern)
	for pos := 0; pos < len(u); pos++ {
		cur := u[pos]
		switch {
		case cur >= 'A' && cur <= 'Z' || cur >= 'a' && cur <= 'z':
			start := pos
			pos++
			for pos < len(u) && u[pos] == cur {
				pos++
			}
			count := pos - start
			c := byte(cur)
			if strings.IndexByte(patternLetters, c) < 0 {
				if strings.IndexByte(jdkPatternLetters, c) < 0 {
					panic(NewIllegalArgumentException("Unknown pattern letter: " + string(c)))
				}
				panic(NewUnsupportedOperationException("DateTimeFormatter pattern letter '" + string(c) + "' is not supported by this runtime"))
			}
			b.parseField(c, count, patternFields[c])
			pos--
		case cur == '\'':
			start := pos
			pos++
			for ; pos < len(u); pos++ {
				if u[pos] == '\'' {
					if pos+1 < len(u) && u[pos+1] == '\'' {
						pos++
					} else {
						break
					}
				}
			}
			if pos >= len(u) {
				panic(NewIllegalArgumentException("Pattern ends with an incomplete string literal: " + pattern))
			}
			str := u[start+1 : pos]
			if len(str) == 0 {
				b.appendLiteral('\'')
			} else {
				b.appendLiteralString(units(strings.ReplaceAll(fromUnits(str), "''", "'")))
			}
		case cur == '[' || cur == ']':
			panic(NewUnsupportedOperationException("DateTimeFormatter optional sections are not supported by this runtime"))
		case cur == '{' || cur == '}' || cur == '#':
			panic(NewIllegalArgumentException("Pattern includes reserved character: '" + fromUnits([]uint16{cur}) + "'"))
		default:
			b.appendLiteral(cur)
		}
	}
	return b.toFormatter(resolveSmart)
}

func tooMany(c byte) {
	panic(NewIllegalArgumentException("Too many pattern letters: " + string(c)))
}

// parseField is DateTimeFormatterBuilder.parseField.
func (b *dtfBuilder) parseField(cur byte, count int, f *ChronoField) {
	standalone := false
	switch cur {
	case 'u', 'y':
		switch {
		case count == 2:
			b.appendValueReduced(f, 2, 2, reducedBaseDate)
		case count < 4:
			b.appendValueFull(f, count, 19, signNormal)
		default:
			b.appendValueFull(f, count, 19, signExceedsPad)
		}
	case 'L', 'q', 'M', 'Q', 'E':
		if cur == 'L' || cur == 'q' {
			standalone = true
		}
		switch count {
		case 1, 2:
			switch {
			case cur == 'E':
				b.appendInternal(&textPP{f, styleShort})
			case count == 1:
				b.appendValue(f)
			default:
				b.appendValueW(f, 2)
			}
		case 3:
			if standalone {
				b.appendInternal(&textPP{f, styleShortStandalone})
			} else {
				b.appendInternal(&textPP{f, styleShort})
			}
		case 4:
			if standalone {
				b.appendInternal(&textPP{f, styleFullStandalone})
			} else {
				b.appendInternal(&textPP{f, styleFull})
			}
		case 5:
			if standalone {
				b.appendInternal(&textPP{f, styleNarrowStandalone})
			} else {
				b.appendInternal(&textPP{f, styleNarrow})
			}
		default:
			tooMany(cur)
		}
	case 'a':
		if count != 1 {
			tooMany(cur)
		}
		b.appendInternal(&textPP{f, styleShort})
	case 'S':
		b.appendFraction(fieldNanoOfSecond, count, count, false)
	case 'd', 'h', 'H', 'k', 'K', 'm', 's':
		switch count {
		case 1:
			b.appendValue(f)
		case 2:
			b.appendValueW(f, count)
		default:
			tooMany(cur)
		}
	case 'D':
		switch count {
		case 1:
			b.appendValue(f)
		case 2, 3:
			b.appendValueFull(f, count, 3, signNotNegative)
		default:
			tooMany(cur)
		}
	case 'n':
		b.appendValueFull(f, count, 19, signNotNegative)
	}
}

// Format is DateTimeFormatter.format(TemporalAccessor).
func (f *DateTimeFormatter) Format(temporal any) string {
	nonNullArgNamed(temporal, "temporal")
	var buf []uint16
	f.pp.format(&printCtx{temporal: temporal}, &buf)
	return fromUnits(buf)
}

// parsed is java.time.format.Parsed.
type parsed struct {
	fields     map[*ChronoField]int64
	zone       *ZoneOffset
	date       *LocalDate
	time       *LocalTime
	excessDays *Period
	resolver   int
	leapSecond bool
}

var parsedClass = jdkClass("java.time.format.Parsed", KindClass)

func (p *parsed) Class_() *Class { return parsedClass }

func newParsed() *parsed {
	return &parsed{fields: map[*ChronoField]int64{}, excessDays: PeriodZero}
}

func (p *parsed) copy() *parsed {
	q := newParsed()
	for k, v := range p.fields {
		q.fields[k] = v
	}
	q.zone, q.leapSecond = p.zone, p.leapSecond
	return q
}

func (p *parsed) put(f *ChronoField, v int64) { p.fields[f] = v }

func (p *parsed) remove(f *ChronoField) (int64, bool) {
	v, ok := p.fields[f]
	delete(p.fields, f)
	return v, ok
}

func (p *parsed) has(f *ChronoField) bool { _, ok := p.fields[f]; return ok }

// sortedFields is the fields in a fixed order (the JDK's HashMap order
// follows identity hashes).
func (p *parsed) sortedFields() []*ChronoField {
	out := make([]*ChronoField, 0, len(p.fields))
	for f := range p.fields {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return fieldOrder(out[i]) < fieldOrder(out[j]) })
	return out
}

func fieldOrder(f *ChronoField) int {
	if f == fieldQuarterOfYear {
		return 100
	}
	return int(f.ordinal)
}

// ToString is Parsed.toString.
func (p *parsed) ToString() string {
	var b strings.Builder
	b.WriteByte('{')
	for i, f := range p.sortedFields() {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(f.text + "=" + LongToString(p.fields[f]))
	}
	b.WriteString("},ISO")
	if p.zone != nil {
		b.WriteString("," + p.zone.ToString() + ",-1")
	}
	if p.date != nil || p.time != nil {
		b.WriteString(" resolved to ")
		if p.date != nil {
			b.WriteString(p.date.ToString())
			if p.time != nil {
				b.WriteString("T" + p.time.ToString())
			}
		} else {
			b.WriteString(p.time.ToString())
		}
	}
	return b.String()
}

func (p *parsed) isSupported(f *ChronoField) bool {
	if p.has(f) {
		return true
	}
	if p.date != nil && fieldSupported(p.date, f) {
		return true
	}
	return p.time != nil && fieldSupported(p.time, f)
}

func (p *parsed) getLong(f *ChronoField) int64 {
	if v, ok := p.fields[f]; ok {
		return v
	}
	if p.date != nil && fieldSupported(p.date, f) {
		return fieldGetLong(p.date, f)
	}
	if p.time != nil && fieldSupported(p.time, f) {
		return fieldGetLong(p.time, f)
	}
	panic(f.unsupported())
}

// get is TemporalAccessor.get on Parsed.
func (p *parsed) get(f *ChronoField) int32 {
	if !p.isSupported(f) {
		panic(f.unsupported())
	}
	if f.minS < math.MinInt32 || f.maxL > math.MaxInt32 {
		panic(New1((*UnsupportedTemporalTypeException).InitM, "Invalid field "+f.text+" for get() method, use getLong() instead"))
	}
	v := p.getLong(f)
	if v < f.minS || v > f.maxL {
		panic(f.invalid(v))
	}
	return int32(v)
}

// updateField is Parsed.updateCheckConflict(target, change, value).
func (p *parsed) updateField(target, change *ChronoField, v int64) {
	old, had := p.fields[change]
	p.fields[change] = v
	if had && old != v {
		panic(NewDateTimeException("Conflict found: " + change.text + " " + LongToString(old) + " differs from " + change.text + " " + LongToString(v) + " while resolving  " + target.text))
	}
}

func (p *parsed) updateDate(d *LocalDate) {
	if p.date != nil {
		if d != nil && !p.date.Equals(d) {
			panic(NewDateTimeException("Conflict found: Fields resolved to two different dates: " + p.date.ToString() + " " + d.ToString()))
		}
	} else if d != nil {
		p.date = d
	}
}

func (p *parsed) updateTime(t *LocalTime, period *Period) {
	if p.time != nil {
		if !p.time.Equals(t) {
			panic(NewDateTimeException("Conflict found: Fields resolved to different times: " + p.time.ToString() + " " + t.ToString()))
		}
		if !p.excessDays.IsZero() && !period.IsZero() && !p.excessDays.Equals(period) {
			panic(NewDateTimeException("Conflict found: Fields resolved to different excess periods: " + p.excessDays.ToString() + " " + period.ToString()))
		}
		p.excessDays = period
		return
	}
	p.time = t
	p.excessDays = period
}

// addFieldValue is AbstractChronology.addFieldValue.
func (p *parsed) addFieldValue(f *ChronoField, v int64) {
	if old, ok := p.fields[f]; ok && old != v {
		panic(NewDateTimeException("Conflict found: " + f.text + " " + LongToString(old) + " differs from " + f.text + " " + LongToString(v)))
	}
	p.fields[f] = v
}

// resolve is Parsed.resolve.
func (p *parsed) resolve(resolver int) {
	p.resolver = resolver
	p.resolveFields()
	p.resolveTimeLenient()
	p.crossCheck()
	p.resolvePeriod()
	p.resolveFractional()
	p.resolveInstant()
}

func (p *parsed) resolveFields() {
	p.resolveInstantFields()
	p.resolveDateFields()
	p.resolveTimeFields()
}

func (p *parsed) resolveInstantFields() {
	if !p.has(fieldInstantSeconds) {
		return
	}
	if p.zone != nil {
		p.resolveInstantFields0(p.zone)
	} else if off, ok := p.fields[fieldOffsetSeconds]; ok {
		p.resolveInstantFields0(ZoneOffsetOfTotalSeconds(int32(off)))
	}
}

func (p *parsed) resolveInstantFields0(zone *ZoneOffset) {
	z := ZonedDateTimeOfInstant(InstantOfEpochSecond(p.fields[fieldInstantSeconds]), zone)
	p.updateDate(z.ldt.date)
	p.updateField(fieldInstantSeconds, fieldSecondOfDay, int64(z.ldt.time.ToSecondOfDay()))
	p.updateField(fieldInstantSeconds, fieldOffsetSeconds, int64(z.off.seconds))
}

// resolveDateFields is IsoChronology.resolveDate.
func (p *parsed) resolveDateFields() {
	p.updateDate(p.resolveDate())
}

func (p *parsed) resolveDate() *LocalDate {
	if v, ok := p.remove(fieldEpochDay); ok {
		return LocalDateOfEpochDay(v)
	}
	if pm, ok := p.remove(fieldProlepticMonth); ok {
		if p.resolver != resolveLenient {
			fieldProlepticMonth.checkValidValue(pm)
		}
		p.addFieldValue(fieldMonthOfYear, floorMod(pm, 12)+1)
		p.addFieldValue(fieldYear, floorDiv(pm, 12))
	}
	if yoe, ok := p.remove(fieldYearOfEra); ok {
		if p.resolver != resolveLenient {
			fieldYearOfEra.checkValidValue(yoe)
		}
		era, hasEra := p.remove(fieldEra)
		switch {
		case !hasEra:
			year, hasYear := p.fields[fieldYear]
			if p.resolver == resolveStrict {
				if hasYear {
					if year > 0 {
						p.addFieldValue(fieldYear, yoe)
					} else {
						p.addFieldValue(fieldYear, MathSubtractExactLong(1, yoe))
					}
				} else {
					p.put(fieldYearOfEra, yoe)
				}
			} else if !hasYear || year > 0 {
				p.addFieldValue(fieldYear, yoe)
			} else {
				p.addFieldValue(fieldYear, MathSubtractExactLong(1, yoe))
			}
		case era == 1:
			p.addFieldValue(fieldYear, yoe)
		case era == 0:
			p.addFieldValue(fieldYear, MathSubtractExactLong(1, yoe))
		default:
			panic(NewDateTimeException("Invalid value for era: " + LongToString(era)))
		}
	} else if era, ok := p.fields[fieldEra]; ok {
		fieldEra.checkValidValue(era)
	}
	if !p.has(fieldYear) {
		return nil
	}
	if p.has(fieldMonthOfYear) {
		if p.has(fieldDayOfMonth) {
			return p.resolveYMD()
		}
		if p.has(fieldAlignedWoM) && (p.has(fieldAlignedDoWM) || p.has(fieldDayOfWeek)) {
			panic(NewUnsupportedOperationException("jago: resolving aligned weeks is not modelled"))
		}
	}
	if p.has(fieldDayOfYear) {
		y, _ := p.remove(fieldYear)
		yi := fieldYear.checkValidIntValue(y)
		doy, _ := p.remove(fieldDayOfYear)
		if p.resolver == resolveLenient {
			return LocalDateOfYearDay(yi, 1).PlusDays(MathSubtractExactLong(doy, 1))
		}
		return LocalDateOfYearDay(yi, fieldDayOfYear.checkValidIntValue(doy))
	}
	if p.has(fieldAlignedWoY) && (p.has(fieldAlignedDoWY) || p.has(fieldDayOfWeek)) {
		panic(NewUnsupportedOperationException("jago: resolving aligned weeks is not modelled"))
	}
	return nil
}

// resolveYMD is IsoChronology.resolveYMD.
func (p *parsed) resolveYMD() *LocalDate {
	yv, _ := p.remove(fieldYear)
	y := fieldYear.checkValidIntValue(yv)
	if p.resolver == resolveLenient {
		mv, _ := p.remove(fieldMonthOfYear)
		dv, _ := p.remove(fieldDayOfMonth)
		return LocalDateOf(y, 1, 1).PlusMonths(MathSubtractExactLong(mv, 1)).PlusDays(MathSubtractExactLong(dv, 1))
	}
	mv, _ := p.remove(fieldMonthOfYear)
	moy := fieldMonthOfYear.checkValidIntValue(mv)
	dv, _ := p.remove(fieldDayOfMonth)
	dom := fieldDayOfMonth.checkValidIntValue(dv)
	if p.resolver == resolveSmart {
		switch moy {
		case 4, 6, 9, 11:
			dom = min(dom, 30)
		case 2:
			dom = min(dom, monthLength(2, isLeap(int64(y))))
		}
	}
	return LocalDateOf(y, moy, dom)
}

func (p *parsed) resolveTimeFields() {
	strict, smart := p.resolver == resolveStrict, p.resolver == resolveSmart
	if ch, ok := p.remove(fieldClockHourDay); ok {
		if strict || (smart && ch != 0) {
			fieldClockHourDay.checkValidValue(ch)
		}
		if ch == 24 {
			ch = 0
		}
		p.updateField(fieldClockHourDay, fieldHourOfDay, ch)
	}
	if ch, ok := p.remove(fieldClockHourAmPm); ok {
		if strict || (smart && ch != 0) {
			fieldClockHourAmPm.checkValidValue(ch)
		}
		if ch == 12 {
			ch = 0
		}
		p.updateField(fieldClockHourAmPm, fieldHourOfAmPm, ch)
	}
	if p.has(fieldAmPmOfDay) && p.has(fieldHourOfAmPm) {
		ap, _ := p.remove(fieldAmPmOfDay)
		hap, _ := p.remove(fieldHourOfAmPm)
		if p.resolver == resolveLenient {
			p.updateField(fieldAmPmOfDay, fieldHourOfDay, MathAddExactLong(MathMultiplyExactLong(ap, 12), hap))
		} else {
			fieldAmPmOfDay.checkValidValue(ap)
			fieldHourOfAmPm.checkValidValue(hap)
			p.updateField(fieldAmPmOfDay, fieldHourOfDay, ap*12+hap)
		}
	}
	if nod, ok := p.remove(fieldNanoOfDay); ok {
		if p.resolver != resolveLenient {
			fieldNanoOfDay.checkValidValue(nod)
		}
		p.updateField(fieldNanoOfDay, fieldHourOfDay, nod/3600_000_000_000)
		p.updateField(fieldNanoOfDay, fieldMinuteOfHour, (nod/60_000_000_000)%60)
		p.updateField(fieldNanoOfDay, fieldSecondOfMinute, (nod/1_000_000_000)%60)
		p.updateField(fieldNanoOfDay, fieldNanoOfSecond, nod%1_000_000_000)
	}
	if sod, ok := p.remove(fieldSecondOfDay); ok {
		if p.resolver != resolveLenient {
			fieldSecondOfDay.checkValidValue(sod)
		}
		p.updateField(fieldSecondOfDay, fieldHourOfDay, sod/3600)
		p.updateField(fieldSecondOfDay, fieldMinuteOfHour, (sod/60)%60)
		p.updateField(fieldSecondOfDay, fieldSecondOfMinute, sod%60)
	}
	if nos, ok := p.fields[fieldNanoOfSecond]; ok {
		if p.resolver != resolveLenient {
			fieldNanoOfSecond.checkValidValue(nos)
		}
		if cos, ok := p.remove(fieldMicroOfSecond); ok {
			if p.resolver != resolveLenient {
				fieldMicroOfSecond.checkValidValue(cos)
			}
			nos = cos*1000 + nos%1000
			p.updateField(fieldMicroOfSecond, fieldNanoOfSecond, nos)
		}
		if los, ok := p.remove(fieldMilliOfSecond); ok {
			if p.resolver != resolveLenient {
				fieldMilliOfSecond.checkValidValue(los)
			}
			p.updateField(fieldMilliOfSecond, fieldNanoOfSecond, los*1_000_000+nos%1_000_000)
		}
	}
	if p.has(fieldHourOfDay) && p.has(fieldMinuteOfHour) && p.has(fieldSecondOfMinute) && p.has(fieldNanoOfSecond) {
		hod, _ := p.remove(fieldHourOfDay)
		moh, _ := p.remove(fieldMinuteOfHour)
		som, _ := p.remove(fieldSecondOfMinute)
		nos, _ := p.remove(fieldNanoOfSecond)
		p.resolveTime(hod, moh, som, nos)
	}
}

func (p *parsed) resolveTimeLenient() {
	if p.time == nil {
		if los, ok := p.remove(fieldMilliOfSecond); ok {
			if cosOld, ok := p.fields[fieldMicroOfSecond]; ok {
				cos := los*1_000 + cosOld%1_000
				p.updateField(fieldMilliOfSecond, fieldMicroOfSecond, cos)
				delete(p.fields, fieldMicroOfSecond)
				p.put(fieldNanoOfSecond, cos*1_000)
			} else {
				p.put(fieldNanoOfSecond, los*1_000_000)
			}
		} else if cos, ok := p.remove(fieldMicroOfSecond); ok {
			p.put(fieldNanoOfSecond, cos*1_000)
		}
		if !p.has(fieldHourOfDay) && !p.has(fieldMinuteOfHour) && !p.has(fieldSecondOfMinute) && !p.has(fieldNanoOfSecond) && p.resolver != resolveStrict {
			if ap, ok := p.remove(fieldAmPmOfDay); ok {
				if p.resolver == resolveLenient {
					p.resolveTime(MathAddExactLong(MathMultiplyExactLong(ap, 12), 6), 0, 0, 0)
				} else {
					fieldAmPmOfDay.checkValidValue(ap)
					p.resolveTime(ap*12+6, 0, 0, 0)
				}
			}
		}
		if hod, ok := p.fields[fieldHourOfDay]; ok {
			moh, hasM := p.fields[fieldMinuteOfHour]
			som, hasS := p.fields[fieldSecondOfMinute]
			nos, hasN := p.fields[fieldNanoOfSecond]
			if (!hasM && (hasS || hasN)) || (hasM && !hasS && hasN) {
				return
			}
			p.resolveTime(hod, moh, som, nos)
			delete(p.fields, fieldHourOfDay)
			delete(p.fields, fieldMinuteOfHour)
			delete(p.fields, fieldSecondOfMinute)
			delete(p.fields, fieldNanoOfSecond)
		}
	}
	if p.resolver != resolveLenient {
		for _, f := range p.sortedFields() {
			if f.isTimeBased() {
				f.checkValidValue(p.fields[f])
			}
		}
	}
}

func (p *parsed) resolveTime(hod, moh, som, nos int64) {
	if p.resolver == resolveLenient {
		total := MathMultiplyExactLong(hod, 3600_000_000_000)
		total = MathAddExactLong(total, MathMultiplyExactLong(moh, 60_000_000_000))
		total = MathAddExactLong(total, MathMultiplyExactLong(som, 1_000_000_000))
		total = MathAddExactLong(total, nos)
		excess := int32(floorDiv(total, nanosPerDay))
		p.updateTime(localTimeOfNanoOfDay(floorMod(total, nanosPerDay)), PeriodOfDays(excess))
		return
	}
	mohV := fieldMinuteOfHour.checkValidIntValue(moh)
	nosV := fieldNanoOfSecond.checkValidIntValue(nos)
	if p.resolver == resolveSmart && hod == 24 && mohV == 0 && som == 0 && nosV == 0 {
		p.updateTime(localMidnight, PeriodOfDays(1))
		return
	}
	hodV := fieldHourOfDay.checkValidIntValue(hod)
	somV := fieldSecondOfMinute.checkValidIntValue(som)
	p.updateTime(LocalTimeOf(hodV, mohV, somV, nosV), PeriodZero)
}

func (p *parsed) resolvePeriod() {
	if p.date != nil && p.time != nil && !p.excessDays.IsZero() {
		p.date = p.date.PlusPeriod(p.excessDays)
		p.excessDays = PeriodZero
	}
}

func (p *parsed) resolveFractional() {
	if p.time == nil && (p.has(fieldInstantSeconds) || p.has(fieldSecondOfDay) || p.has(fieldSecondOfMinute)) {
		if nos, ok := p.fields[fieldNanoOfSecond]; ok {
			p.put(fieldMicroOfSecond, nos/1000)
			p.put(fieldMilliOfSecond, nos/1000000)
		} else {
			p.put(fieldNanoOfSecond, 0)
			p.put(fieldMicroOfSecond, 0)
			p.put(fieldMilliOfSecond, 0)
		}
	}
}

func (p *parsed) resolveInstant() {
	if p.has(fieldInstantSeconds) || p.date == nil || p.time == nil {
		return
	}
	if off, ok := p.fields[fieldOffsetSeconds]; ok {
		o := ZoneOffsetOfTotalSeconds(int32(off))
		p.put(fieldInstantSeconds, ZonedDateTimeOf(&LocalDateTime{p.date, p.time}, o).ToEpochSecond())
	} else if p.zone != nil {
		p.put(fieldInstantSeconds, ZonedDateTimeOf(&LocalDateTime{p.date, p.time}, p.zone).ToEpochSecond())
	}
}

func (p *parsed) crossCheck() {
	if p.date != nil {
		p.crossCheckWith(p.date)
	}
	if p.time != nil {
		p.crossCheckWith(p.time)
		if p.date != nil && len(p.fields) > 0 {
			p.crossCheckWith(&LocalDateTime{p.date, p.time})
		}
	}
}

func (p *parsed) crossCheckWith(target any) {
	for _, f := range p.sortedFields() {
		if !fieldSupported(target, f) {
			continue
		}
		var v1 int64
		if tryRuntime(func() { v1 = fieldGetLong(target, f) }) {
			continue
		}
		v2 := p.fields[f]
		if v1 != v2 {
			panic(NewDateTimeException("Conflict found: Field " + f.text + " " + LongToString(v1) + " differs from " + f.text + " " + LongToString(v2) + " derived from " + Str(target)))
		}
		delete(p.fields, f)
	}
}

// tryRuntime runs f and reports whether it threw a Java exception.
func tryRuntime(f func()) (threw bool) {
	defer func() {
		if r := recover(); r != nil {
			if Caught(r) == nil {
				panic(r)
			}
			threw = true
		}
	}()
	f()
	return false
}

// parseResolved is DateTimeFormatter.parseResolved0 and the error
// wrapping of parse(text, query).
func (f *DateTimeFormatter) parseResolved(cs any) (*parsed, []uint16) {
	if cs == nil {
		panic(NewNullPointerException("text"))
	}
	text := units(CharSequenceToString(cs))
	abbr := fromUnits(text)
	if len(text) > 64 {
		abbr = fromUnits(text[:64]) + "..."
	}
	c := newParseCtx()
	pos := f.pp.parse(c, text, 0)
	if pos < 0 {
		panic(New1((*DateTimeParseException).InitM, "Text '"+abbr+"' could not be parsed at index "+strconv.Itoa(^pos)))
	}
	if pos < len(text) {
		panic(New1((*DateTimeParseException).InitM, "Text '"+abbr+"' could not be parsed, unparsed text found at index "+strconv.Itoa(pos)))
	}
	p := c.cur()
	return p, text
}

// parseQuery is parse(text, query): resolution and the query, any
// RuntimeException other than DateTimeParseException wrapped.
func parseQuery[T any](f *DateTimeFormatter, cs any, query func(*parsed) T) (out T) {
	if cs == nil {
		panic(NewNullPointerException("text"))
	}
	text := units(CharSequenceToString(cs))
	abbr := fromUnits(text)
	if len(text) > 64 {
		abbr = fromUnits(text[:64]) + "..."
	}
	defer func() {
		if r := recover(); r != nil {
			t := Caught(r)
			if t == nil {
				panic(r)
			}
			if _, ok := t.Self().(interface {
				As_DateTimeParseException() *DateTimeParseException
			}); ok {
				panic(r)
			}
			if _, ok := t.Self().(interface{ As_RuntimeException() *RuntimeException }); !ok {
				panic(r)
			}
			panic(New2((*DateTimeParseException).InitMC, "Text '"+abbr+"' could not be parsed: "+t.GetMessage(), t).Self())
		}
	}()
	p, _ := needFormatter(f).parseResolved(cs)
	p.resolve(f.resolver)
	return query(p)
}

// LocalDateParseWith is LocalDate.parse(CharSequence, formatter).
func LocalDateParseWith(cs any, f *DateTimeFormatter) *LocalDate {
	return parseQuery(needFormatter(f), cs, func(p *parsed) *LocalDate { return localDateFrom(p) })
}

// LocalTimeParseWith is LocalTime.parse(CharSequence, formatter).
func LocalTimeParseWith(cs any, f *DateTimeFormatter) *LocalTime {
	return parseQuery(needFormatter(f), cs, func(p *parsed) *LocalTime { return localTimeFrom(p) })
}

// LocalDateTimeParseWith is LocalDateTime.parse(CharSequence, formatter).
func LocalDateTimeParseWith(cs any, f *DateTimeFormatter) *LocalDateTime {
	return parseQuery(needFormatter(f), cs, func(p *parsed) *LocalDateTime { return localDateTimeFrom(p) })
}

// LocalDateParse is LocalDate.parse(CharSequence): ISO_LOCAL_DATE.
func LocalDateParse(cs any) *LocalDate { return LocalDateParseWith(cs, isoLocalDate) }

// LocalTimeParse is LocalTime.parse(CharSequence): ISO_LOCAL_TIME.
func LocalTimeParse(cs any) *LocalTime { return LocalTimeParseWith(cs, isoLocalTime) }

// LocalDateTimeParse is LocalDateTime.parse(CharSequence).
func LocalDateTimeParse(cs any) *LocalDateTime { return LocalDateTimeParseWith(cs, isoLocalDateTime) }

// InstantParse is Instant.parse: ISO_INSTANT.
func InstantParse(cs any) *Instant {
	return parseQuery(isoInstant, cs, func(p *parsed) *Instant { return instantFrom(p) })
}

// OffsetDateTimeParse is OffsetDateTime.parse: ISO_OFFSET_DATE_TIME.
func OffsetDateTimeParse(cs any) *OffsetDateTime {
	return parseQuery(isoOffsetDateTime, cs, func(p *parsed) *OffsetDateTime { return offsetDateTimeFrom(p) })
}

// ZonedDateTimeParse is ZonedDateTime.parse: ISO_ZONED_DATE_TIME.
func ZonedDateTimeParse(cs any) *ZonedDateTime {
	return parseQuery(isoZonedDateTime, cs, func(p *parsed) *ZonedDateTime { return zonedDateTimeFrom(p) })
}

// DateTimePatternUnsupported says why DateTimeFormatter.ofPattern of a
// constant pattern would throw UnsupportedOperationException in this
// runtime (a letter or section it does not implement), or "" when it
// builds or throws what the JDK throws: the translator refuses such a
// constant where it is written.
func DateTimePatternUnsupported(pattern string) (why string) {
	defer func() {
		if p := recover(); p != nil {
			if u, ok := p.(*UnsupportedOperationException); ok {
				why = u.GetMessage()
			}
		}
	}()
	DateTimeFormatterOfPattern(pattern)
	return ""
}
