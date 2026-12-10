// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"hash"
	"math"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/md4"
	"golang.org/x/crypto/scrypt"

	"github.com/marcelocantos/jago/rt/java"
)

// PasswordEncoder is org.springframework.security.crypto.password.PasswordEncoder.
// A raw password is a CharSequence: a string, or nil for null.
type PasswordEncoder interface {
	Encode(rawPassword any) string
	Matches(rawPassword any, encodedPassword string) bool
	UpgradeEncoding(encodedPassword string) bool
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(illegalState("no random source: " + err.Error()))
	}
	return b
}

// rawString is rawPassword.toString(), with the JVM's
// NullPointerException for null.
func rawString(raw any, call, name string) string {
	if raw == nil {
		panic(java.NewNullPointerException("Cannot invoke \"java.lang.CharSequence." + call + "\" because \"" + name + "\" is null"))
	}
	return java.CharSequenceToString(raw)
}

// emptyArguments is the check Spring Security 7's
// AbstractValidatingPasswordEncoder makes before any encoder compares:
// a null or empty raw password, or a null or empty stored one, never
// matches (Spring Security 6 compared them, so an empty password could
// match an empty or a {noop} stored one).
func emptyArguments(raw any, encoded string) bool {
	return raw == nil || java.CharSequenceIsEmpty(raw) || encoded == java.NullString || encoded == ""
}

func bytesEqual(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }

// hexDecode is org.springframework.security.crypto.codec.Hex.decode.
func hexDecode(s string) []byte {
	if s == java.NullString {
		panic(java.NewNullPointerException("Cannot invoke \"java.lang.CharSequence.length()\" because \"s\" is null"))
	}
	u := java.StringToCharArray(s)
	if len(u)%2 != 0 {
		panic(illegalArgument("Hex-encoded string must have an even number of characters"))
	}
	out := make([]byte, len(u)/2)
	for i := 0; i < len(u); i += 2 {
		msb, lsb := hexDigit(u[i]), hexDigit(u[i+1])
		if msb < 0 || lsb < 0 {
			panic(illegalArgument("Detected a Non-hex character at " + strconv.Itoa(i+1) + " or " + strconv.Itoa(i+2) + " position"))
		}
		out[i/2] = byte(msb<<4 | lsb)
	}
	return out
}

func hexDigit(c uint16) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// subArray is EncodingUtils.subArray(array, 0, n), with the JVM's
// message when the array is too short.
func subArray(array []byte, n int) []byte {
	if n > len(array) {
		panic(java.New1((*java.ArrayIndexOutOfBoundsException).InitM,
			"arraycopy: last source index "+strconv.Itoa(n)+" out of bounds for byte["+strconv.Itoa(len(array))+"]"))
	}
	return array[:n]
}

// NoOpPasswordEncoder compares in plain text.
type NoOpPasswordEncoder struct{ java.Object }

var noOpPasswordEncoder = func() *NoOpPasswordEncoder {
	e := &NoOpPasswordEncoder{}
	e.SetSelf(e)
	return e
}()

// NoOpPasswordEncoderInstance is NoOpPasswordEncoder.getInstance().
func NoOpPasswordEncoderInstance() *NoOpPasswordEncoder { return noOpPasswordEncoder }

func (e *NoOpPasswordEncoder) Encode(raw any) string {
	if line().validatingEncoders && raw == nil {
		return java.NullString
	}
	return rawString(raw, "toString()", "rawPassword")
}
func (e *NoOpPasswordEncoder) Matches(raw any, encoded string) bool {
	if line().validatingEncoders && emptyArguments(raw, encoded) {
		return false
	}
	s := rawString(raw, "toString()", "rawPassword")
	return encoded != java.NullString && s == encoded
}
func (e *NoOpPasswordEncoder) UpgradeEncoding(string) bool { return false }

// DelegatingPasswordEncoder reads the {id} prefix of a stored value and
// delegates to the encoder of that id.
type DelegatingPasswordEncoder struct {
	java.Object
	idForEncode string
	encoders    map[string]PasswordEncoder
	// defaultForMatches is defaultPasswordEncoderForMatches; nil is
	// Spring's encoder that refuses with a message.
	defaultForMatches PasswordEncoder
}

var delegatingPasswordEncoderClass = java.JDKClass("org.springframework.security.crypto.password.DelegatingPasswordEncoder")

// NewDelegatingPasswordEncoder is DelegatingPasswordEncoder(idForEncode, idToPasswordEncoder).
func NewDelegatingPasswordEncoder(idForEncode string, encoders map[string]PasswordEncoder) *DelegatingPasswordEncoder {
	if idForEncode == java.NullString {
		panic(illegalArgument("idForEncode cannot be null"))
	}
	if _, ok := encoders[idForEncode]; !ok {
		panic(illegalArgument("idForEncode " + idForEncode + "is not found in idToPasswordEncoder " + mapKeys(encoders)))
	}
	e := &DelegatingPasswordEncoder{idForEncode: idForEncode, encoders: encoders}
	e.SetSelf(e)
	return e
}

func mapKeys(m map[string]PasswordEncoder) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return "[" + strings.Join(keys, ", ") + "]"
}

// CreateDelegatingPasswordEncoder is
// PasswordEncoderFactories.createDelegatingPasswordEncoder().
func CreateDelegatingPasswordEncoder() *DelegatingPasswordEncoder {
	return NewDelegatingPasswordEncoder("bcrypt", map[string]PasswordEncoder{
		"bcrypt":                     NewBCryptPasswordEncoder(nil),
		"ldap":                       NewLdapShaPasswordEncoder(),
		"MD4":                        NewMd4PasswordEncoder(),
		"MD5":                        NewMessageDigestPasswordEncoder("MD5"),
		"noop":                       NoOpPasswordEncoderInstance(),
		"pbkdf2":                     Pbkdf2DefaultsForSpringSecurity_v5_5(),
		"pbkdf2@SpringSecurity_v5_8": Pbkdf2DefaultsForSpringSecurity_v5_8(),
		"scrypt":                     SCryptDefaultsForSpringSecurity_v4_1(),
		"scrypt@SpringSecurity_v5_8": SCryptDefaultsForSpringSecurity_v5_8(),
		"SHA-1":                      NewMessageDigestPasswordEncoder("SHA-1"),
		"SHA-256":                    NewMessageDigestPasswordEncoder("SHA-256"),
		"sha256":                     NewStandardPasswordEncoder(),
		"argon2":                     Argon2DefaultsForSpringSecurity_v5_2(),
		"argon2@SpringSecurity_v5_8": Argon2DefaultsForSpringSecurity_v5_8(),
	})
}

func (e *DelegatingPasswordEncoder) Class_() *java.Class { return delegatingPasswordEncoderClass }

// SetDefaultPasswordEncoderForMatches is the setter.
func (e *DelegatingPasswordEncoder) SetDefaultPasswordEncoderForMatches(d PasswordEncoder) {
	if d == nil {
		panic(illegalArgument("defaultPasswordEncoderForMatches cannot be null"))
	}
	e.defaultForMatches = d
}

func (e *DelegatingPasswordEncoder) Encode(raw any) string {
	if line().validatingEncoders && raw == nil {
		return java.NullString
	}
	return "{" + e.idForEncode + "}" + e.encoders[e.idForEncode].Encode(raw)
}

// extractID returns the id of a prefixed value and whether there is one.
func extractID(prefixed string) (string, bool) {
	if prefixed == java.NullString || !strings.HasPrefix(prefixed, "{") {
		return "", false
	}
	end := strings.Index(prefixed, "}")
	if end < 0 {
		return "", false
	}
	return prefixed[1:end], true
}

func extractEncoded(prefixed string) string {
	return prefixed[strings.Index(prefixed, "}")+1:]
}

func (e *DelegatingPasswordEncoder) Matches(raw any, prefixed string) bool {
	if line().validatingEncoders && emptyArguments(raw, prefixed) {
		return false
	}
	if raw == nil && prefixed == java.NullString {
		return true
	}
	id, ok := extractID(prefixed)
	delegate := e.encoders[id]
	if !ok || delegate == nil {
		if e.defaultForMatches != nil {
			return e.defaultForMatches.Matches(raw, prefixed)
		}
		return unmappedIDMatches(prefixed)
	}
	return delegate.Matches(raw, extractEncoded(prefixed))
}

// unmappedIDMatches is UnmappedIdPasswordEncoder.matches: it always throws.
func unmappedIDMatches(prefixed string) bool {
	if id, ok := extractID(prefixed); ok && !java.StringIsBlank(id) {
		panic(illegalArgument("There is no password encoder mapped for the id '" + id + "'. Check your configuration to ensure it matches one of the registered encoders."))
	}
	if prefixed != java.NullString && !java.StringIsBlank(prefixed) {
		start := strings.Index(prefixed, "{")
		end := -1
		if start >= 0 {
			if i := strings.Index(prefixed[start:], "}"); i >= 0 {
				end = start + i
			}
		} else {
			end = strings.Index(prefixed, "}")
		}
		if start < 0 && end < 0 {
			panic(illegalArgument("Given that there is no default password encoder configured, each password must have a password encoding prefix. Please either prefix this password with '{noop}' or set a default password encoder in `DelegatingPasswordEncoder`."))
		}
	}
	panic(illegalArgument("The name of the password encoder is improperly formatted or incomplete. The format should be '{ENCODER}password'."))
}

func (e *DelegatingPasswordEncoder) UpgradeEncoding(prefixed string) bool {
	if line().validatingEncoders && (prefixed == java.NullString || prefixed == "") {
		return false
	}
	id, ok := extractID(prefixed)
	if !ok || !equalsIgnoreCase(e.idForEncode, id) {
		return true
	}
	if line().validatingEncoders {
		// Spring Security 7 asks the encoder of idForEncode, whatever
		// the case of the stored id.
		return e.encoders[e.idForEncode].UpgradeEncoding(extractEncoded(prefixed))
	}
	delegate := e.encoders[id]
	if delegate == nil {
		panic(java.NewNullPointerException("Cannot invoke \"org.springframework.security.crypto.password.PasswordEncoder.upgradeEncoding(String)\" because the return value of \"java.util.Map.get(Object)\" is null"))
	}
	return delegate.UpgradeEncoding(extractEncoded(prefixed))
}

// Pbkdf2PasswordEncoder is org.springframework.security.crypto.password.Pbkdf2PasswordEncoder
// with the hash written in hex.
type Pbkdf2PasswordEncoder struct {
	java.Object
	secret     []byte
	saltLength int
	iterations int
	hashWidth  int // bits
	newHash    func() hash.Hash
}

func newPbkdf2(saltLength, iterations int, newHash func() hash.Hash) *Pbkdf2PasswordEncoder {
	e := &Pbkdf2PasswordEncoder{saltLength: saltLength, iterations: iterations, hashWidth: 256, newHash: newHash}
	e.SetSelf(e)
	return e
}

// Pbkdf2DefaultsForSpringSecurity_v5_8 is the factory method of that name.
func Pbkdf2DefaultsForSpringSecurity_v5_8() *Pbkdf2PasswordEncoder {
	return newPbkdf2(16, 310000, sha256.New)
}

// Pbkdf2DefaultsForSpringSecurity_v5_5 is the factory method of that name.
func Pbkdf2DefaultsForSpringSecurity_v5_5() *Pbkdf2PasswordEncoder {
	return newPbkdf2(8, 185000, sha1.New)
}

func (e *Pbkdf2PasswordEncoder) derive(raw string, salt []byte) []byte {
	key, err := pbkdf2.Key(e.newHash, string(utf8GetBytes(raw)), append(append([]byte{}, salt...), e.secret...), e.iterations, e.hashWidth/8)
	if err != nil {
		panic(illegalState("Could not create hash: " + err.Error()))
	}
	return append(append([]byte{}, salt...), key...)
}

func (e *Pbkdf2PasswordEncoder) Encode(raw any) string {
	if line().validatingEncoders && raw == nil {
		return java.NullString
	}
	return hex.EncodeToString(e.derive(rawString(raw, "toString()", "rawPassword"), randomBytes(e.saltLength)))
}

func (e *Pbkdf2PasswordEncoder) Matches(raw any, encoded string) bool {
	if line().validatingEncoders && emptyArguments(raw, encoded) {
		return false
	}
	digested := hexDecode(encoded)
	salt := subArray(digested, e.saltLength)
	return bytesEqual(digested, e.derive(rawString(raw, "toString()", "rawPassword"), salt))
}

func (e *Pbkdf2PasswordEncoder) UpgradeEncoding(string) bool { return false }

// SCryptPasswordEncoder is org.springframework.security.crypto.scrypt.SCryptPasswordEncoder.
type SCryptPasswordEncoder struct {
	java.Object
	cpuCost, memoryCost, parallelization, keyLength, saltLength int
}

func newSCrypt(cpuCost, memoryCost, parallelization, keyLength, saltLength int) *SCryptPasswordEncoder {
	e := &SCryptPasswordEncoder{cpuCost: cpuCost, memoryCost: memoryCost, parallelization: parallelization, keyLength: keyLength, saltLength: saltLength}
	e.SetSelf(e)
	return e
}

// SCryptDefaultsForSpringSecurity_v5_8 is the factory method of that name.
func SCryptDefaultsForSpringSecurity_v5_8() *SCryptPasswordEncoder {
	return newSCrypt(65536, 8, 1, 32, 16)
}

// SCryptDefaultsForSpringSecurity_v4_1 is the factory method of that name.
func SCryptDefaultsForSpringSecurity_v4_1() *SCryptPasswordEncoder {
	return newSCrypt(16384, 8, 1, 32, 64)
}

func scryptGenerate(password string, salt []byte, n, r, p, keyLen int) []byte {
	// Bouncy Castle's argument checks, with its messages.
	if n <= 1 || n&(n-1) != 0 {
		panic(illegalArgument("Cost parameter N must be > 1 and a power of 2"))
	}
	if r == 1 && n >= 65536 {
		panic(illegalArgument("Cost parameter N must be > 1 and < 65536."))
	}
	if r < 1 {
		panic(illegalArgument("Block size r must be >= 1."))
	}
	maxParallel := math.MaxInt32 / (128 * r * 8)
	if p < 1 || p > maxParallel {
		panic(illegalArgument("Parallelisation parameter p must be >= 1 and <= " + strconv.Itoa(maxParallel) + " (based on block size r of " + strconv.Itoa(r) + ")"))
	}
	if keyLen < 1 {
		panic(illegalArgument("Generated key length dkLen must be >= 1."))
	}
	key, err := scrypt.Key(springUtf8Encode(password), salt, n, r, p, keyLen)
	if err != nil {
		panic(illegalArgument(err.Error()))
	}
	return key
}

func (e *SCryptPasswordEncoder) Encode(raw any) string {
	if line().validatingEncoders && raw == nil {
		return java.NullString
	}
	password := rawString(raw, "length()", "csq")
	salt := randomBytes(e.saltLength)
	derived := scryptGenerate(password, salt, e.cpuCost, e.memoryCost, e.parallelization, e.keyLength)
	params := int64(math.Log(float64(e.cpuCost))/math.Log(2))<<16 | int64(e.memoryCost)<<8 | int64(e.parallelization)
	return "$" + strconv.FormatInt(params, 16) + "$" + base64.StdEncoding.EncodeToString(salt) + "$" + base64.StdEncoding.EncodeToString(derived)
}

// javaSplit is String.split on a literal separator: trailing empty
// strings are dropped.
func javaSplit(s, sep string) []string {
	parts := strings.Split(s, sep)
	for len(parts) > 1 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

func scryptParams(part string) (cpuCost, memoryCost, parallelization int) {
	params := java.ParseLongRadix(part, 16)
	cpu := math.Pow(2, float64(params>>16&0xffff))
	// (int) of a double saturates.
	if cpu > math.MaxInt32 {
		cpuCost = math.MaxInt32
	} else {
		cpuCost = int(cpu)
	}
	return cpuCost, int(int32(params)) >> 8 & 0xff, int(int32(params)) & 0xff
}

func (e *SCryptPasswordEncoder) Matches(raw any, encoded string) bool {
	if line().validatingEncoders && emptyArguments(raw, encoded) {
		return false
	}
	// Spring Security 6 refuses a stored value shorter than the key
	// length before decoding it; 7 decodes it (and may throw).
	if raw == nil || encoded == java.NullString || (!line().validatingEncoders && java.StringLength(encoded) < int32(e.keyLength)) {
		return false
	}
	parts := javaSplit(encoded, "$")
	if len(parts) != 4 {
		return false
	}
	cpuCost, memoryCost, parallelization := scryptParams(parts[1])
	salt := javaBase64Decode(parts[2])
	derived := javaBase64Decode(parts[3])
	generated := scryptGenerate(java.CharSequenceToString(raw), salt, cpuCost, memoryCost, parallelization, e.keyLength)
	return bytesEqual(derived, generated)
}

func (e *SCryptPasswordEncoder) UpgradeEncoding(encoded string) bool {
	if line().validatingEncoders && (encoded == java.NullString || encoded == "") {
		return false
	}
	if encoded == java.NullString || encoded == "" {
		return false
	}
	parts := javaSplit(encoded, "$")
	if len(parts) != 4 {
		panic(illegalArgument("Encoded password does not look like SCrypt: " + encoded))
	}
	cpuCost, memoryCost, parallelization := scryptParams(parts[1])
	return cpuCost < e.cpuCost || memoryCost < e.memoryCost || parallelization < e.parallelization
}

// javaBase64Decode is java.util.Base64.getDecoder().decode: the
// standard alphabet, padding optional, nothing else allowed.
func javaBase64Decode(s string) []byte {
	out, msg := base64DecodeStrict(s)
	if msg != "" {
		panic(illegalArgument(msg))
	}
	return out
}

func base64DecodeStrict(s string) ([]byte, string) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	if len(s) == 1 {
		// Base64.Decoder.decodedOutLength, before any character is read.
		return nil, "Input byte[] should at least have 2 bytes for base64 bytes"
	}
	var out []byte
	bits, shift := 0, 18
	i := 0
	for i < len(s) {
		c := s[i]
		i++
		if c == '=' {
			// "==" is needed after two characters of a unit, "=" after three.
			if (shift == 6 && (i == len(s) || s[i] != '=')) || shift == 18 {
				return nil, "Input byte array has wrong 4-byte ending unit"
			}
			if shift == 6 {
				i++
			}
			break
		}
		v := strings.IndexByte(alphabet, c)
		if v < 0 {
			return nil, "Illegal base64 character " + strconv.FormatInt(int64(c), 16)
		}
		bits |= v << shift
		shift -= 6
		if shift < 0 {
			out = append(out, byte(bits>>16), byte(bits>>8), byte(bits))
			bits, shift = 0, 18
		}
	}
	switch shift {
	case 6:
		out = append(out, byte(bits>>16))
	case 0:
		out = append(out, byte(bits>>16), byte(bits>>8))
	case 12:
		return nil, "Last unit does not have enough valid bits"
	}
	if i < len(s) {
		return nil, "Input byte array has incorrect ending byte at " + strconv.Itoa(i)
	}
	return out, ""
}

// Argon2PasswordEncoder is org.springframework.security.crypto.argon2.Argon2PasswordEncoder.
type Argon2PasswordEncoder struct {
	java.Object
	saltLength, hashLength, parallelism, memory, iterations int
}

func newArgon2(saltLength, hashLength, parallelism, memory, iterations int) *Argon2PasswordEncoder {
	e := &Argon2PasswordEncoder{saltLength: saltLength, hashLength: hashLength, parallelism: parallelism, memory: memory, iterations: iterations}
	e.SetSelf(e)
	return e
}

// Argon2DefaultsForSpringSecurity_v5_8 is the factory method of that name.
func Argon2DefaultsForSpringSecurity_v5_8() *Argon2PasswordEncoder {
	return newArgon2(16, 32, 1, 1<<14, 2)
}

// Argon2DefaultsForSpringSecurity_v5_2 is the factory method of that name.
func Argon2DefaultsForSpringSecurity_v5_2() *Argon2PasswordEncoder {
	return newArgon2(16, 32, 1, 1<<12, 3)
}

func (e *Argon2PasswordEncoder) Encode(raw any) string {
	if line().validatingEncoders && raw == nil {
		return java.NullString
	}
	password := rawString(raw, "toString()", "rawPassword")
	salt := randomBytes(e.saltLength)
	h := argon2.IDKey(bouncyCastleUTF8(password), salt, uint32(e.iterations), uint32(e.memory), uint8(e.parallelism), uint32(e.hashLength))
	return "$argon2id$v=19$m=" + strconv.Itoa(e.memory) + ",t=" + strconv.Itoa(e.iterations) + ",p=" + strconv.Itoa(e.parallelism) +
		"$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(h)
}

type argon2Hash struct {
	kind                        string
	version                     int
	memory, iterations, threads int
	salt, hash                  []byte
}

// argon2Decode is Argon2EncodingUtils.decode; the second result is the
// IllegalArgumentException message when the value is malformed. Where
// Spring indexes past the parts it split (too few '$' parts), it throws
// ArrayIndexOutOfBoundsException, which matches() does not catch: that
// is thrown here.
func argon2Decode(encoded string) (*argon2Hash, string) {
	parts := javaSplit(encoded, "$")
	if len(parts) < 4 {
		return nil, "Invalid encoded Argon2-hash"
	}
	h := &argon2Hash{version: 0x10}
	current := 1
	switch parts[current] {
	case "argon2d", "argon2i", "argon2id":
		h.kind = parts[current]
	default:
		return nil, "Invalid algorithm type: " + parts[current]
	}
	current++
	if strings.HasPrefix(parts[current], "v=") {
		v, err := strconv.Atoi(parts[current][2:])
		if err != nil {
			return nil, "For input string: \"" + parts[current][2:] + "\""
		}
		h.version = v
		current++
	}
	if current >= len(parts) {
		panic(java.New1((*java.ArrayIndexOutOfBoundsException).InitM, "Index "+strconv.Itoa(current)+" out of bounds for length "+strconv.Itoa(len(parts))))
	}
	perf := strings.Split(parts[current], ",")
	current++
	if len(perf) != 3 {
		return nil, "Amount of performance parameters invalid"
	}
	for i, want := range []struct{ prefix, name string }{{"m=", "memory"}, {"t=", "iterations"}, {"p=", "parallelity"}} {
		if !strings.HasPrefix(perf[i], want.prefix) {
			return nil, "Invalid " + want.name + " parameter"
		}
		v, err := strconv.Atoi(perf[i][2:])
		if err != nil {
			return nil, "For input string: \"" + perf[i][2:] + "\""
		}
		switch i {
		case 0:
			h.memory = v
		case 1:
			h.iterations = v
		case 2:
			h.threads = v
		}
	}
	// The salt is decoded before the hash is indexed, as Spring does.
	outOfBounds := func(i int) {
		if i >= len(parts) {
			panic(java.New1((*java.ArrayIndexOutOfBoundsException).InitM, "Index "+strconv.Itoa(i)+" out of bounds for length "+strconv.Itoa(len(parts))))
		}
	}
	outOfBounds(current)
	var msg string
	if h.salt, msg = base64DecodeStrict(parts[current]); msg != "" {
		return nil, msg
	}
	outOfBounds(current + 1)
	if h.hash, msg = base64DecodeStrict(parts[current+1]); msg != "" {
		return nil, msg
	}
	return h, ""
}

func (e *Argon2PasswordEncoder) Matches(raw any, encoded string) bool {
	if line().validatingEncoders && emptyArguments(raw, encoded) {
		return false
	}
	if encoded == java.NullString {
		return false
	}
	h, msg := argon2Decode(encoded)
	if msg != "" {
		return false
	}
	password := bouncyCastleUTF8(rawString(raw, "toString()", "rawPassword"))
	if len(h.hash) < 4 {
		// Bouncy Castle's Argon2BytesGenerator.generateBytes.
		panic(java.NewIllegalStateException("output length less than 4"))
	}
	var computed []byte
	switch h.kind {
	case "argon2id":
		computed = argon2.IDKey(password, h.salt, uint32(h.iterations), uint32(h.memory), uint8(h.threads), uint32(len(h.hash)))
	case "argon2i":
		computed = argon2.Key(password, h.salt, uint32(h.iterations), uint32(h.memory), uint8(h.threads), uint32(len(h.hash)))
	default:
		panic(java.NewUnsupportedOperationException("rt/security: Argon2 type " + h.kind + " is not implemented"))
	}
	return bytesEqual(h.hash, computed)
}

func (e *Argon2PasswordEncoder) UpgradeEncoding(encoded string) bool {
	if line().validatingEncoders && (encoded == java.NullString || encoded == "") {
		return false
	}
	if encoded == java.NullString || encoded == "" {
		return false
	}
	h, msg := argon2Decode(encoded)
	if msg != "" {
		panic(illegalArgument(msg))
	}
	return h.memory < e.memory || h.iterations < e.iterations
}

// StandardPasswordEncoder is the deprecated salted, iterated SHA-256
// encoder ("sha256").
type StandardPasswordEncoder struct{ java.Object }

// NewStandardPasswordEncoder is `new StandardPasswordEncoder()`.
func NewStandardPasswordEncoder() *StandardPasswordEncoder {
	e := &StandardPasswordEncoder{}
	e.SetSelf(e)
	return e
}

func (e *StandardPasswordEncoder) digest(raw string, salt []byte) []byte {
	value := append(append([]byte{}, salt...), springUtf8Encode(raw)...)
	for i := 0; i < 1024; i++ {
		sum := sha256.Sum256(value)
		value = sum[:]
	}
	return append(append([]byte{}, salt...), value...)
}

func (e *StandardPasswordEncoder) Encode(raw any) string {
	if line().validatingEncoders && raw == nil {
		return java.NullString
	}
	return hex.EncodeToString(e.digest(rawString(raw, "length()", "csq"), randomBytes(8)))
}

func (e *StandardPasswordEncoder) Matches(raw any, encoded string) bool {
	if line().validatingEncoders && emptyArguments(raw, encoded) {
		return false
	}
	digested := hexDecode(encoded)
	salt := subArray(digested, 8)
	return bytesEqual(digested, e.digest(rawString(raw, "length()", "csq"), salt))
}

func (e *StandardPasswordEncoder) UpgradeEncoding(string) bool { return false }

// MessageDigestPasswordEncoder is the deprecated digest encoder with a
// {salt} prefix: MD5, SHA-1, SHA-256 and, as Md4PasswordEncoder, MD4.
type MessageDigestPasswordEncoder struct {
	java.Object
	newHash func() hash.Hash
}

// NewMessageDigestPasswordEncoder is MessageDigestPasswordEncoder(algorithm).
func NewMessageDigestPasswordEncoder(algorithm string) *MessageDigestPasswordEncoder {
	e := &MessageDigestPasswordEncoder{}
	e.SetSelf(e)
	switch algorithm {
	case "MD5":
		e.newHash = md5.New
	case "SHA-1":
		e.newHash = sha1.New
	case "SHA-256":
		e.newHash = sha256.New
	default:
		panic(illegalState("No such algorithm [" + algorithm + "]"))
	}
	return e
}

// NewMd4PasswordEncoder is `new Md4PasswordEncoder()`.
func NewMd4PasswordEncoder() *MessageDigestPasswordEncoder {
	e := &MessageDigestPasswordEncoder{newHash: md4.New}
	e.SetSelf(e)
	return e
}

func (e *MessageDigestPasswordEncoder) digest(salt string, raw any) string {
	// rawPassword + salt: a null raw password is the text "null".
	h := e.newHash()
	h.Write(springUtf8Encode(java.Str(raw) + salt))
	return salt + hex.EncodeToString(h.Sum(nil))
}

func (e *MessageDigestPasswordEncoder) Encode(raw any) string {
	if line().validatingEncoders && raw == nil {
		return java.NullString
	}
	return e.digest("{"+base64.StdEncoding.EncodeToString(randomBytes(32))+"}", raw)
}

func (e *MessageDigestPasswordEncoder) Matches(raw any, encoded string) bool {
	if line().validatingEncoders && emptyArguments(raw, encoded) {
		return false
	}
	if encoded == java.NullString {
		panic(java.NewNullPointerException("Cannot invoke \"String.indexOf(String)\" because \"prefixEncodedPassword\" is null"))
	}
	salt := ""
	if strings.HasPrefix(encoded, "{") {
		if end := strings.Index(encoded, "}"); end >= 0 {
			salt = encoded[:end+1]
		}
	}
	return bytesEqual(springUtf8Encode(encoded), springUtf8Encode(e.digest(salt, raw)))
}

func (e *MessageDigestPasswordEncoder) UpgradeEncoding(string) bool { return false }

// LdapShaPasswordEncoder is the deprecated {SHA} and {SSHA} encoder.
type LdapShaPasswordEncoder struct{ java.Object }

// NewLdapShaPasswordEncoder is `new LdapShaPasswordEncoder()`.
func NewLdapShaPasswordEncoder() *LdapShaPasswordEncoder {
	e := &LdapShaPasswordEncoder{}
	e.SetSelf(e)
	return e
}

func (e *LdapShaPasswordEncoder) encode(raw string, salt []byte) string {
	h := sha1.New()
	h.Write(springUtf8Encode(raw))
	h.Write(salt)
	prefix := "{SSHA}"
	if len(salt) == 0 {
		prefix = "{SHA}"
	}
	return prefix + base64.StdEncoding.EncodeToString(append(h.Sum(nil), salt...))
}

func (e *LdapShaPasswordEncoder) Encode(raw any) string {
	if line().validatingEncoders && raw == nil {
		return java.NullString
	}
	return e.encode(rawString(raw, "length()", "csq"), randomBytes(8))
}

func (e *LdapShaPasswordEncoder) Matches(raw any, encoded string) bool {
	if line().validatingEncoders && emptyArguments(raw, encoded) {
		return false
	}
	if encoded == java.NullString {
		panic(java.NewNullPointerException("Cannot invoke \"String.startsWith(String)\" because \"encPass\" is null"))
	}
	if !strings.HasPrefix(encoded, "{") {
		if raw == nil {
			return false
		}
		return bytesEqual(springUtf8Encode(encoded), springUtf8Encode(java.CharSequenceToString(raw)))
	}
	second := strings.LastIndex(encoded, "}")
	if second < 0 {
		panic(illegalArgument("Couldn't find closing brace for SHA prefix"))
	}
	prefix := encoded[:second+1]
	var salt []byte
	switch prefix {
	case "{SSHA}", "{ssha}":
		hashAndSalt := javaBase64Decode(encoded[6:])
		if len(hashAndSalt) < 20 {
			panic(java.NewNegativeArraySizeException(strconv.Itoa(len(hashAndSalt) - 20)))
		}
		salt = hashAndSalt[20:]
	case "{SHA}", "{sha}":
	default:
		panic(illegalArgument("Unsupported password prefix '" + prefix + "'"))
	}
	if raw == nil {
		// Utf8.encode(null).
		panic(java.NewNullPointerException("Cannot invoke \"java.lang.CharSequence.length()\" because \"csq\" is null"))
	}
	computed := e.encode(java.CharSequenceToString(raw), salt)[len(prefix):]
	return bytesEqual(springUtf8Encode(computed), springUtf8Encode(encoded[len(prefix):]))
}

func (e *LdapShaPasswordEncoder) UpgradeEncoding(string) bool { return false }
