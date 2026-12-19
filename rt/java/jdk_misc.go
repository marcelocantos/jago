// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "crypto/rand"

// Locale, Base64, SecureRandom: the smaller JDK types a service uses.

var (
	localeClass       = jdkClass("java.util.Locale", KindClass)
	base64EncoderCls  = jdkClass("java.util.Base64$Encoder", KindClass)
	base64DecoderCls  = jdkClass("java.util.Base64$Decoder", KindClass)
	secureRandomClass = jdkClass("java.security.SecureRandom", KindClass)
)

// Locale is java.util.Locale for a language and a region: the forms
// Locale.of(language) and Locale.of(language, country) make. A locale
// with a variant, script or extension is not modelled.
type Locale struct {
	lang, country string
}

func (l *Locale) Class_() *Class { return localeClass }

// The constants of Locale.
var (
	LocaleROOT               = &Locale{}
	LocaleENGLISH            = &Locale{lang: "en"}
	LocaleFRENCH             = &Locale{lang: "fr"}
	LocaleGERMAN             = &Locale{lang: "de"}
	LocaleITALIAN            = &Locale{lang: "it"}
	LocaleJAPANESE           = &Locale{lang: "ja"}
	LocaleKOREAN             = &Locale{lang: "ko"}
	LocaleCHINESE            = &Locale{lang: "zh"}
	LocaleSIMPLIFIEDCHINESE  = &Locale{lang: "zh", country: "CN"}
	LocaleTRADITIONALCHINESE = &Locale{lang: "zh", country: "TW"}
	LocaleFRANCE             = &Locale{lang: "fr", country: "FR"}
	LocaleGERMANY            = &Locale{lang: "de", country: "DE"}
	LocaleITALY              = &Locale{lang: "it", country: "IT"}
	LocaleJAPAN              = &Locale{lang: "ja", country: "JP"}
	LocaleKOREA              = &Locale{lang: "ko", country: "KR"}
	LocaleUK                 = &Locale{lang: "en", country: "GB"}
	LocaleUS                 = &Locale{lang: "en", country: "US"}
	LocaleCANADA             = &Locale{lang: "en", country: "CA"}
	LocaleCANADAFRENCH       = &Locale{lang: "fr", country: "CA"}
	LocaleCHINA              = LocaleSIMPLIFIEDCHINESE
	LocalePRC                = LocaleSIMPLIFIEDCHINESE
	LocaleTAIWAN             = LocaleTRADITIONALCHINESE
)

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func asciiUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}

// LocaleOf is Locale.of(String): the language, in lower case.
func LocaleOf(lang string) *Locale {
	if lang == NullString {
		panic(NewNullPointerException(NullString))
	}
	return &Locale{lang: asciiLower(lang)}
}

// LocaleOf2 is Locale.of(String, String): language in lower case,
// country in upper case.
func LocaleOf2(lang, country string) *Locale {
	if lang == NullString || country == NullString {
		panic(NewNullPointerException(NullString))
	}
	return &Locale{lang: asciiLower(lang), country: asciiUpper(country)}
}

func (l *Locale) GetLanguage() string { return l.lang }
func (l *Locale) GetCountry() string  { return l.country }

// ToString is Locale.toString: language_COUNTRY.
func (l *Locale) ToString() string {
	if l.country == "" {
		return l.lang
	}
	return l.lang + "_" + l.country
}

// ToLanguageTag is Locale.toLanguageTag for a language and a region: a
// language that is not 2 to 8 letters, or a region that is not 2 letters
// or 3 digits, is not well formed and the JDK leaves it out ("und" for a
// missing language). The runtime does the same for those two cases only;
// anything else it refuses rather than guess.
func (l *Locale) ToLanguageTag() string {
	lang := l.lang
	if !wellFormedLanguage(lang) {
		if lang != "" {
			panic(NewUnsupportedOperationException("jago: Locale.toLanguageTag of an ill-formed language is not modelled"))
		}
		lang = "und"
	}
	if l.country == "" {
		return lang
	}
	if !wellFormedRegion(l.country) {
		panic(NewUnsupportedOperationException("jago: Locale.toLanguageTag of an ill-formed region is not modelled"))
	}
	return lang + "-" + l.country
}

func wellFormedLanguage(s string) bool {
	if len(s) < 2 || len(s) > 8 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}

func wellFormedRegion(s string) bool {
	switch len(s) {
	case 2:
		return s[0] >= 'A' && s[0] <= 'Z' && s[1] >= 'A' && s[1] <= 'Z'
	case 3:
		return s[0] >= '0' && s[0] <= '9' && s[1] >= '0' && s[1] <= '9' && s[2] >= '0' && s[2] <= '9'
	}
	return false
}

func (l *Locale) Equals(o any) bool {
	p, ok := o.(*Locale)
	return ok && *p == *l
}

// HashCode is Locale.hashCode of a locale with no script, variant or
// extension: BaseLocale's 31-polynomial over language, script, region
// and variant.
func (l *Locale) HashCode() int32 {
	h := StringHashCode(l.lang)
	h = 31*h + StringHashCode("")
	h = 31*h + StringHashCode(l.country)
	h = 31*h + StringHashCode("")
	return h
}

// localeSensitiveCase reports whether the locale has a case-mapping
// rule of its own (Turkish, Azeri, Lithuanian), which the runtime does
// not model.
func localeSensitiveCase(l *Locale) bool {
	switch l.lang {
	case "tr", "az", "lt":
		return true
	}
	return false
}

// StringToLowerCaseLocale is String.toLowerCase(Locale).
func StringToLowerCaseLocale(s string, l *Locale) string {
	if l == nil {
		panic(NewNullPointerException(NullString))
	}
	if localeSensitiveCase(l) {
		panic(NewUnsupportedOperationException("jago: locale-sensitive case mapping for " + l.lang + " is not modelled"))
	}
	return StringToLowerCase(s)
}

// StringToUpperCaseLocale is String.toUpperCase(Locale).
func StringToUpperCaseLocale(s string, l *Locale) string {
	if l == nil {
		panic(NewNullPointerException(NullString))
	}
	if localeSensitiveCase(l) {
		panic(NewUnsupportedOperationException("jago: locale-sensitive case mapping for " + l.lang + " is not modelled"))
	}
	return StringToUpperCase(s)
}

// Base64.

// Base64Encoder is java.util.Base64.Encoder.
type Base64Encoder struct {
	url, pad bool
}

// Base64Decoder is java.util.Base64.Decoder.
type Base64Decoder struct{ url bool }

func (e *Base64Encoder) Class_() *Class { return base64EncoderCls }
func (d *Base64Decoder) Class_() *Class { return base64DecoderCls }

// Base64GetEncoder and the others are Base64's factory methods.
// The JDK hands out one Encoder and Decoder of each kind.
var (
	base64Encoder    = &Base64Encoder{pad: true}
	base64UrlEncoder = &Base64Encoder{url: true, pad: true}
	base64Decoder    = &Base64Decoder{}
	base64UrlDecoder = &Base64Decoder{url: true}
)

func Base64GetEncoder() *Base64Encoder    { return base64Encoder }
func Base64GetUrlEncoder() *Base64Encoder { return base64UrlEncoder }
func Base64GetDecoder() *Base64Decoder    { return base64Decoder }
func Base64GetUrlDecoder() *Base64Decoder { return base64UrlDecoder }

// WithoutPadding is Encoder.withoutPadding.
func (e *Base64Encoder) WithoutPadding() *Base64Encoder {
	return &Base64Encoder{url: e.url, pad: false}
}

const (
	base64Std = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	base64URL = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
)

func (e *Base64Encoder) encode(src []int8) []byte {
	alpha := base64Std
	if e.url {
		alpha = base64URL
	}
	out := make([]byte, 0, (len(src)+2)/3*4)
	i := 0
	for ; i+3 <= len(src); i += 3 {
		v := uint32(uint8(src[i]))<<16 | uint32(uint8(src[i+1]))<<8 | uint32(uint8(src[i+2]))
		out = append(out, alpha[v>>18&63], alpha[v>>12&63], alpha[v>>6&63], alpha[v&63])
	}
	switch len(src) - i {
	case 1:
		b0 := uint32(uint8(src[i]))
		out = append(out, alpha[b0>>2], alpha[(b0<<4)&63])
		if e.pad {
			out = append(out, '=', '=')
		}
	case 2:
		b0, b1 := uint32(uint8(src[i])), uint32(uint8(src[i+1]))
		out = append(out, alpha[b0>>2], alpha[(b0<<4)&63|b1>>4], alpha[(b1<<2)&63])
		if e.pad {
			out = append(out, '=')
		}
	}
	return out
}

// EncodeToString is Encoder.encodeToString.
func (e *Base64Encoder) EncodeToString(src []int8) string {
	if src == nil {
		panic(NewNullPointerException("Cannot read the array length because \"src\" is null"))
	}
	return string(e.encode(src))
}

// Encode is Encoder.encode(byte[]).
func (e *Base64Encoder) Encode(src []int8) []int8 {
	if src == nil {
		panic(NewNullPointerException("Cannot read the array length because \"src\" is null"))
	}
	b := e.encode(src)
	out := make([]int8, len(b))
	for i, c := range b {
		out[i] = int8(c)
	}
	return out
}

func (d *Base64Decoder) decodeTable(b byte) int {
	switch {
	case b >= 'A' && b <= 'Z':
		return int(b - 'A')
	case b >= 'a' && b <= 'z':
		return int(b-'a') + 26
	case b >= '0' && b <= '9':
		return int(b-'0') + 52
	case b == '+' && !d.url:
		return 62
	case b == '/' && !d.url:
		return 63
	case b == '-' && d.url:
		return 62
	case b == '_' && d.url:
		return 63
	case b == '=':
		return -2
	}
	return -1
}

// Decode is Decoder.decode(byte[]), as the JDK's decodedOutLength and
// decode0 do, with their messages.
func (d *Base64Decoder) Decode(src []int8) []int8 {
	if src == nil {
		panic(NewNullPointerException("Cannot read the array length because \"src\" is null"))
	}
	sl := len(src)
	// decodedOutLength
	n := 0
	if sl != 0 {
		if sl < 2 {
			panic(NewIllegalArgumentException("Input byte[] should at least have 2 bytes for base64 bytes"))
		}
		paddings := 0
		if src[sl-1] == '=' {
			paddings++
			if src[sl-2] == '=' {
				paddings++
			}
		}
		if paddings == 0 && sl&3 != 0 {
			paddings = 4 - sl&3
		}
		n = 3*((sl+3)/4) - paddings
	}
	dst := make([]int8, n)
	dp, sp, bits, shift := 0, 0, 0, 18
	put := func(v int) {
		if dp >= len(dst) {
			panic(New1((*ArrayIndexOutOfBoundsException).InitM, "Index "+IntToString(int32(dp))+" out of bounds for length "+IntToString(int32(len(dst)))))
		}
		dst[dp] = int8(v)
		dp++
	}
	for sp < sl {
		b := d.decodeTable(byte(src[sp]))
		sp++
		if b < 0 {
			if b == -2 {
				if shift == 6 {
					if sp == sl || src[sp] != '=' {
						panic(NewIllegalArgumentException("Input byte array has wrong 4-byte ending unit"))
					}
					sp++
				} else if shift == 18 {
					panic(NewIllegalArgumentException("Input byte array has wrong 4-byte ending unit"))
				}
				break
			}
			panic(NewIllegalArgumentException("Illegal base64 character " + IntToStringRadix(int32(src[sp-1]), 16)))
		}
		bits |= b << shift
		shift -= 6
		if shift < 0 {
			put(bits >> 16)
			put(bits >> 8)
			put(bits)
			shift, bits = 18, 0
		}
	}
	switch shift {
	case 6:
		put(bits >> 16)
	case 0:
		put(bits >> 16)
		put(bits >> 8)
	case 12:
		panic(NewIllegalArgumentException("Last unit does not have enough valid bits"))
	}
	if sp < sl {
		panic(NewIllegalArgumentException("Input byte array has incorrect ending byte at " + IntToString(int32(sp))))
	}
	return dst[:dp]
}

// DecodeString is Decoder.decode(String): the string's ISO-8859-1 bytes.
func (d *Base64Decoder) DecodeString(s string) []int8 {
	if s == NullString {
		panic(NewNullPointerException("Cannot invoke \"String.getBytes(java.nio.charset.Charset)\" because \"src\" is null"))
	}
	return d.Decode(StringGetBytes(s, CharsetLatin1))
}

// SecureRandom is java.security.SecureRandom: the operating system's
// entropy.
type SecureRandom struct{ Object }

func (r *SecureRandom) Class_() *Class { return secureRandomClass }

// NewSecureRandom is `new SecureRandom()`.
func NewSecureRandom() *SecureRandom {
	r := &SecureRandom{}
	r.SetSelf(r)
	return r
}

// NextBytes is SecureRandom.nextBytes.
func (r *SecureRandom) NextBytes(b []int8) {
	nondeterministic("SecureRandom")
	if b == nil {
		panic(NewNullPointerException(NullString))
	}
	buf := make([]byte, len(b))
	if _, err := rand.Read(buf); err != nil {
		panic(NewIllegalStateException("no entropy: " + err.Error()))
	}
	for i, v := range buf {
		b[i] = int8(v)
	}
}
