// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"crypto/rand"
	"crypto/subtle"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// BCrypt as Spring Security's org.springframework.security.crypto.bcrypt.BCrypt
// computes it, so hashes are byte-compatible in both directions: the
// revisions ($2a, $2b, $2y, the buggy $2x and the bare $2), the $2a
// safety tweak for passwords whose sign-extended and correct expansions
// coincide, and its validation messages.

const bcryptSaltLen = 16

var bcryptCiphertext = [6]uint32{0x4f727068, 0x65616e42, 0x65686f6c, 0x64657253, 0x63727944, 0x6f756274}

const bcryptAlphabet = "./ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func bcryptEncode64(d []byte, n int, b *strings.Builder) {
	off := 0
	for off < n {
		c1 := int(d[off])
		off++
		b.WriteByte(bcryptAlphabet[(c1>>2)&0x3f])
		c1 = (c1 & 0x03) << 4
		if off >= n {
			b.WriteByte(bcryptAlphabet[c1&0x3f])
			break
		}
		c2 := int(d[off])
		off++
		c1 |= (c2 >> 4) & 0x0f
		b.WriteByte(bcryptAlphabet[c1&0x3f])
		c1 = (c2 & 0x0f) << 2
		if off >= n {
			b.WriteByte(bcryptAlphabet[c1&0x3f])
			break
		}
		c2 = int(d[off])
		off++
		c1 |= (c2 >> 6) & 0x03
		b.WriteByte(bcryptAlphabet[c1&0x3f])
		b.WriteByte(bcryptAlphabet[c2&0x3f])
	}
}

func bcryptChar64(x uint16) int {
	if x < 128 {
		if i := strings.IndexByte(bcryptAlphabet, byte(x)); i >= 0 {
			return i
		}
	}
	return -1
}

// bcryptDecode64 follows the Java loop exactly, including where it
// stops on a character outside the alphabet.
func bcryptDecode64(s []uint16, max int) []byte {
	var out []byte
	off, n := 0, len(s)
	for off < n-1 && len(out) < max {
		c1 := bcryptChar64(s[off])
		c2 := bcryptChar64(s[off+1])
		off += 2
		if c1 == -1 || c2 == -1 {
			break
		}
		out = append(out, byte(c1<<2)|byte((c2&0x30)>>4))
		if len(out) >= max || off >= n {
			break
		}
		c3 := bcryptChar64(s[off])
		off++
		if c3 == -1 {
			break
		}
		out = append(out, byte((c2&0x0f)<<4)|byte((c3&0x3c)>>2))
		if len(out) >= max || off >= n {
			break
		}
		c4 := bcryptChar64(s[off])
		off++
		out = append(out, byte((c3&0x03)<<6)|byte(c4))
	}
	return out
}

type bcryptState struct {
	p [18]uint32
	s [1024]uint32
}

func (b *bcryptState) encipher(lr []uint32, off int) {
	l, r := lr[off], lr[off+1]
	l ^= b.p[0]
	for i := 0; i <= 14; {
		n := b.s[(l>>24)&0xff]
		n += b.s[0x100|((l>>16)&0xff)]
		n ^= b.s[0x200|((l>>8)&0xff)]
		n += b.s[0x300|(l&0xff)]
		i++
		r ^= n ^ b.p[i]
		n = b.s[(r>>24)&0xff]
		n += b.s[0x100|((r>>16)&0xff)]
		n ^= b.s[0x200|((r>>8)&0xff)]
		n += b.s[0x300|(r&0xff)]
		i++
		l ^= n ^ b.p[i]
	}
	lr[off] = r ^ b.p[17]
	lr[off+1] = l
}

// streamToWords reads four bytes cyclically: the correct word, the word
// of the sign-extension bug, and the accumulated sign flag.
func streamToWords(data []byte, off *int, sign *uint32) (uint32, uint32) {
	var w0, w1 uint32
	for i := 0; i < 4; i++ {
		w0 = (w0 << 8) | uint32(data[*off])
		w1 = (w1 << 8) | uint32(int32(int8(data[*off])))
		if i > 0 {
			*sign |= w1 & 0x80
		}
		*off = (*off + 1) % len(data)
	}
	return w0, w1
}

func (b *bcryptState) key(key []byte, bug bool) {
	off := 0
	var sign uint32
	for i := range b.p {
		w0, w1 := streamToWords(key, &off, &sign)
		if bug {
			b.p[i] ^= w1
		} else {
			b.p[i] ^= w0
		}
	}
	lr := []uint32{0, 0}
	for i := 0; i < len(b.p); i += 2 {
		b.encipher(lr, 0)
		b.p[i], b.p[i+1] = lr[0], lr[1]
	}
	for i := 0; i < len(b.s); i += 2 {
		b.encipher(lr, 0)
		b.s[i], b.s[i+1] = lr[0], lr[1]
	}
}

func (b *bcryptState) ekskey(data, key []byte, bug bool, safety uint32) {
	koff, doff := 0, 0
	var sign, diff uint32
	for i := range b.p {
		w0, w1 := streamToWords(key, &koff, &sign)
		diff |= w0 ^ w1
		if bug {
			b.p[i] ^= w1
		} else {
			b.p[i] ^= w0
		}
	}
	diff |= diff >> 16
	diff &= 0xffff
	diff += 0xffff
	sign <<= 9
	sign &= ^diff & safety
	b.p[0] ^= sign
	lr := []uint32{0, 0}
	var unused uint32
	for i := 0; i < len(b.p); i += 2 {
		w, _ := streamToWords(data, &doff, &unused)
		lr[0] ^= w
		w, _ = streamToWords(data, &doff, &unused)
		lr[1] ^= w
		b.encipher(lr, 0)
		b.p[i], b.p[i+1] = lr[0], lr[1]
	}
	for i := 0; i < len(b.s); i += 2 {
		w, _ := streamToWords(data, &doff, &unused)
		lr[0] ^= w
		w, _ = streamToWords(data, &doff, &unused)
		lr[1] ^= w
		b.encipher(lr, 0)
		b.s[i], b.s[i+1] = lr[0], lr[1]
	}
}

func bcryptRaw(password, salt []byte, logRounds int, bug bool, safety uint32, forCheck bool) []byte {
	var rounds uint64
	if logRounds < 4 || logRounds > 31 {
		if !forCheck || logRounds != 0 {
			panic(illegalArgument("Bad number of rounds"))
		}
	} else {
		rounds = 1 << uint(logRounds)
	}
	if len(salt) != bcryptSaltLen {
		panic(illegalArgument("Bad salt length"))
	}
	if len(password) == 0 {
		// Java indexes an empty array here.
		panic(java.New1((*java.ArrayIndexOutOfBoundsException).InitM, "Index 0 out of bounds for length 0"))
	}
	if bcryptMemo != nil {
		key := string(password) + "\x00" + string(salt) + "\x00" + strconv.Itoa(logRounds) + strconv.FormatBool(bug) + strconv.FormatUint(uint64(safety), 16)
		return bcryptMemo(key, func() []byte { return bcryptCompute(password, salt, rounds, bug, safety) })
	}
	return bcryptCompute(password, salt, rounds, bug, safety)
}

// bcryptMemo is a seam for this package's tests and nothing else: when
// set (export_test.go sets it, so only a test binary has it), a hash
// already computed with the same password, salt, rounds, revision and
// safety bits is answered from memory. bcryptCompute is a pure function
// of those, so the answer is the same bytes; what it saves is the
// 1<<cost repetitions of two key schedules (about 50 ms at cost 10)
// each time a replay sends the same Basic credentials again.
var bcryptMemo func(key string, compute func() []byte) []byte

func bcryptCompute(password []byte, salt []byte, rounds uint64, bug bool, safety uint32) []byte {
	st := &bcryptState{p: bcryptP, s: bcryptS}
	st.ekskey(salt, password, bug, safety)
	for i := uint64(0); i < rounds; i++ {
		st.key(password, bug)
		st.key(salt, false)
	}
	cdata := bcryptCiphertext[:]
	cdata = append([]uint32{}, cdata...)
	for i := 0; i < 64; i++ {
		for j := 0; j < len(cdata)/2; j++ {
			st.encipher(cdata, j<<1)
		}
	}
	out := make([]byte, 0, len(cdata)*4)
	for _, w := range cdata {
		out = append(out, byte(w>>24), byte(w>>16), byte(w>>8), byte(w))
	}
	return out
}

// BCryptHashpw is BCrypt.hashpw(password, salt).
func BCryptHashpw(password, salt string) string {
	return bcryptHashpw(utf8GetBytes(password), salt, false)
}

func bcryptHashpw(password []byte, saltStr string, forCheck bool) string {
	if !forCheck && len(password) > 72 {
		panic(illegalArgument("password cannot be more than 72 bytes"))
	}
	if saltStr == java.NullString {
		panic(illegalArgument("salt cannot be null"))
	}
	salt := java.StringToCharArray(saltStr)
	if len(salt) < 28 {
		panic(illegalArgument("Invalid salt"))
	}
	if salt[0] != '$' || salt[1] != '2' {
		panic(illegalArgument("Invalid salt version"))
	}
	var minor uint16
	off := 3
	if salt[2] != '$' {
		minor = salt[2]
		if (minor != 'a' && minor != 'x' && minor != 'y' && minor != 'b') || salt[3] != '$' {
			panic(illegalArgument("Invalid salt revision"))
		}
		off = 4
	}
	if salt[off+2] > '$' {
		panic(illegalArgument("Missing salt rounds"))
	}
	if off == 4 && len(salt) < 29 {
		panic(illegalArgument("Invalid salt"))
	}
	roundsText := java.StringValueOfChars(salt[off : off+2])
	rounds := int(java.ParseInt(roundsText))
	saltBytes := bcryptDecode64(salt[off+3:off+25], bcryptSaltLen)
	if minor >= 'a' {
		password = append(append([]byte{}, password...), 0)
	}
	var safety uint32
	if minor == 'a' {
		safety = 0x10000
	}
	hashed := bcryptRaw(password, saltBytes, rounds, minor == 'x', safety, forCheck)
	var b strings.Builder
	b.WriteString("$2")
	if minor >= 'a' {
		b.WriteByte(byte(minor))
	}
	b.WriteByte('$')
	if rounds < 10 {
		b.WriteByte('0')
	}
	b.WriteString(strconv.Itoa(rounds))
	b.WriteByte('$')
	bcryptEncode64(saltBytes, len(saltBytes), &b)
	bcryptEncode64(hashed, len(bcryptCiphertext)*4-1, &b)
	return b.String()
}

// BCryptCheckpw is BCrypt.checkpw(plaintext, hashed).
func BCryptCheckpw(plaintext, hashed string) bool {
	computed := bcryptHashpw(utf8GetBytes(plaintext), hashed, true)
	return subtle.ConstantTimeCompare([]byte(hashed), []byte(computed)) == 1
}

// BCryptGensaltRounds is BCrypt.gensalt(log_rounds): the $2a prefix.
func BCryptGensaltRounds(logRounds int32) string { return BCryptGensalt("$2a", logRounds) }

// BCryptGensaltDefault is BCrypt.gensalt(): $2a, 10 rounds.
func BCryptGensaltDefault() string { return BCryptGensalt("$2a", 10) }

// BCryptGensalt is BCrypt.gensalt(prefix, log_rounds).
func BCryptGensalt(prefix string, logRounds int32) string {
	if !strings.HasPrefix(prefix, "$2") || len(prefix) < 3 || (prefix[2] != 'a' && prefix[2] != 'y' && prefix[2] != 'b') {
		panic(illegalArgument("Invalid prefix"))
	}
	if logRounds < 4 || logRounds > 31 {
		panic(illegalArgument("Invalid log_rounds"))
	}
	rnd := make([]byte, bcryptSaltLen)
	if _, err := bcryptSaltSource.Read(rnd); err != nil {
		panic(illegalState("no random source: " + err.Error()))
	}
	var b strings.Builder
	b.WriteString("$2")
	b.WriteByte(prefix[2])
	b.WriteByte('$')
	if logRounds < 10 {
		b.WriteByte('0')
	}
	b.WriteString(strconv.Itoa(int(logRounds)))
	b.WriteByte('$')
	bcryptEncode64(rnd, len(rnd), &b)
	return b.String()
}

// bcryptSaltSource is where gensalt's 16 random bytes come from. Only
// this package's tests replace it (export_test.go), with a source that
// repeats a few salts so bcryptMemo can answer the rest.
var bcryptSaltSource io.Reader = rand.Reader

// BCryptPasswordEncoder is org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder.
type BCryptPasswordEncoder struct {
	java.Object
	version  string
	strength int32
}

var bcryptPasswordEncoderClass = java.JDKClass("org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder")

var bcryptPattern = regexp.MustCompile(`\A\$2(a|y|b)?\$(\d\d)\$[./0-9A-Za-z]{53}\z`)

// BCryptPasswordEncoderArgs are the constructor's arguments. The zero
// value is `new BCryptPasswordEncoder()`: version $2a, strength 10.
type BCryptPasswordEncoderArgs struct {
	// Version is "$2a", "$2b" or "$2y"; empty means "$2a".
	Version string
	// Strength is the log rounds, 4 to 31; -1 or 0 means 10.
	Strength int32
}

// NewBCryptPasswordEncoder builds the encoder.
func NewBCryptPasswordEncoder(args *BCryptPasswordEncoderArgs) *BCryptPasswordEncoder {
	e := &BCryptPasswordEncoder{version: "$2a", strength: 10}
	e.SetSelf(e)
	if args != nil {
		if args.Version != "" {
			e.version = args.Version
		}
		if args.Strength != 0 && args.Strength != -1 {
			if args.Strength < 4 || args.Strength > 31 {
				panic(illegalArgument("Bad strength"))
			}
			e.strength = args.Strength
		}
	}
	return e
}

func (e *BCryptPasswordEncoder) Class_() *java.Class { return bcryptPasswordEncoderClass }

func (e *BCryptPasswordEncoder) Encode(rawPassword any) string {
	if line().validatingEncoders && rawPassword == nil {
		return java.NullString
	}
	if rawPassword == nil {
		panic(illegalArgument("rawPassword cannot be null"))
	}
	return BCryptHashpw(java.CharSequenceToString(rawPassword), BCryptGensalt(e.version, e.strength))
}

func (e *BCryptPasswordEncoder) Matches(rawPassword any, encodedPassword string) bool {
	if line().validatingEncoders && emptyArguments(rawPassword, encodedPassword) {
		return false
	}
	if rawPassword == nil {
		panic(illegalArgument("rawPassword cannot be null"))
	}
	if encodedPassword == java.NullString || encodedPassword == "" {
		return false
	}
	if !bcryptPattern.MatchString(encodedPassword) {
		return false
	}
	return BCryptCheckpw(java.CharSequenceToString(rawPassword), encodedPassword)
}

func (e *BCryptPasswordEncoder) UpgradeEncoding(encodedPassword string) bool {
	if line().validatingEncoders && (encodedPassword == java.NullString || encodedPassword == "") {
		return false
	}
	if encodedPassword == java.NullString || encodedPassword == "" {
		return false
	}
	m := bcryptPattern.FindStringSubmatch(encodedPassword)
	if m == nil {
		panic(illegalArgument("Encoded password does not look like BCrypt: " + encodedPassword))
	}
	strength, _ := strconv.Atoi(m[2])
	return int32(strength) < e.strength
}
