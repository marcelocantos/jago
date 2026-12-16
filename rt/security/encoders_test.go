// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

type encoderCase struct {
	Op       string
	Encoder  string
	Password *string
	Stored   *string
	Result   string
}

// readEncoderCase reads one recorded line. Its strings are Java
// literals (sectest.ParseJavaLiteral): a lone surrogate survives.
func readEncoderCase(line []byte) (*encoderCase, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(line, &raw); err != nil {
		return nil, err
	}
	field := func(name string) (*string, error) {
		v, err := sectest.ParseJavaLiteral(string(raw[name]))
		if err != nil {
			return nil, err
		}
		if v == java.NullString {
			return nil, nil
		}
		return &v, nil
	}
	c := &encoderCase{}
	for _, f := range []struct {
		name string
		to   *string
	}{{"op", &c.Op}, {"encoder", &c.Encoder}, {"result", &c.Result}} {
		v, err := field(f.name)
		if err != nil {
			return nil, err
		}
		if v == nil {
			return nil, fmt.Errorf("%s is null", f.name)
		}
		*f.to = *v
	}
	var err error
	if c.Password, err = field("password"); err != nil {
		return nil, err
	}
	if c.Stored, err = field("stored"); err != nil {
		return nil, err
	}
	return c, nil
}

func testEncoders() map[string]security.PasswordEncoder {
	return map[string]security.PasswordEncoder{
		"bcrypt":        security.NewBCryptPasswordEncoder(nil),
		"bcrypt(4)":     security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Strength: 4}),
		"bcrypt($2B,5)": security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Version: "$2b", Strength: 5}),
		"bcrypt($2Y,4)": security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Version: "$2y", Strength: 4}),
		"delegating":    security.CreateDelegatingPasswordEncoder(),
		"noop":          security.NoOpPasswordEncoderInstance(),
		"pbkdf2(v5_8)":  security.Pbkdf2DefaultsForSpringSecurity_v5_8(),
		"pbkdf2(v5_5)":  security.Pbkdf2DefaultsForSpringSecurity_v5_5(),
		"scrypt(v5_8)":  security.SCryptDefaultsForSpringSecurity_v5_8(),
		"scrypt(v4_1)":  security.SCryptDefaultsForSpringSecurity_v4_1(),
		"argon2(v5_8)":  security.Argon2DefaultsForSpringSecurity_v5_8(),
		"argon2(v5_2)":  security.Argon2DefaultsForSpringSecurity_v5_2(),
		"sha256":        security.NewStandardPasswordEncoder(),
		"MD5":           security.NewMessageDigestPasswordEncoder("MD5"),
		"SHA-1":         security.NewMessageDigestPasswordEncoder("SHA-1"),
		"SHA-256":       security.NewMessageDigestPasswordEncoder("SHA-256"),
		"MD4":           security.NewMd4PasswordEncoder(),
		"ldap":          security.NewLdapShaPasswordEncoder(),
	}
}

// outcome runs f the way the recorder's attempt() does: the result, or
// "error: <class>: <message>".
func outcome(f func() string) (result string) {
	defer func() {
		if r := recover(); r != nil {
			t := java.Caught(r)
			if t == nil {
				panic(r)
			}
			msg := "null"
			if m := t.GetMessage(); m != java.NullString {
				msg = m
			}
			result = "error: " + t.Class_().GetName() + ": " + msg
		}
	}()
	return f()
}

func javaArg(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func javaString(p *string) string {
	if p == nil {
		return java.NullString
	}
	return *p
}

// shape describes an encoded value with the random parts replaced, so
// a value this pack makes can be compared with one Spring made.
func shape(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '+', c == '/', c == '.':
			b.WriteByte('x')
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// TestEncodersAgainstSpring replays every recorded password-encoder
// result, on every recorded line: fixed-salt hashes byte for byte,
// Spring-made hashes verified by the Go encoders, Go-made hashes as
// Spring verified them, and the outcome of matches and upgradeEncoding
// for right, wrong, empty, malformed and null input.
func TestEncodersAgainstSpring(t *testing.T) {
	// The four lines share nothing but the fixture files. UseVersion is
	// process-wide, so each line is a process. The op counts are the
	// kill set: dropping a recorded case fails the child.
	runAcrossLines(t, "TestEncodersAgainstSpring", bootLines, func(t *testing.T, line bootLine) {
		if err := security.UseVersion(line.security); err != nil {
			t.Fatal(err)
		}
		replayEncoders(t, "testdata/fixtures/boot-"+line.boot+"/encoders.jsonl")
	})
}

func replayEncoders(t *testing.T, path string) {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	encoders := testEncoders()
	counts := map[string]int{}
	failures := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for line := 1; sc.Scan(); line++ {
		c, err := readEncoderCase(sc.Bytes())
		if err != nil {
			t.Fatalf("line %d: %v", line, err)
		}
		var got string
		want := c.Result
		switch c.Op {
		case "hashpw":
			got = outcome(func() string { return security.BCryptHashpw(javaString(c.Password), javaString(c.Stored)) })
		case "encode", "encode-null":
			enc := encoders[c.Encoder]
			// The recorder prints String.valueOf of the result.
			got = outcome(func() string { return java.Str(java.SAny(enc.Encode(javaArg(c.Password)))) })
			if !strings.HasPrefix(want, "error: ") && !strings.HasPrefix(got, "error: ") {
				// Random salts: the Go value must have Spring's shape and
				// Spring's value must verify here (the matches lines).
				if c.Encoder != "noop" {
					got, want = shape(got), shape(want)
				}
			}
		case "matches", "matches-null-raw", "matches-null-stored", "go-matches":
			enc := encoders[c.Encoder]
			got = outcome(func() string { return fmt.Sprint(enc.Matches(javaArg(c.Password), javaString(c.Stored))) })
		case "upgrade":
			enc := encoders[c.Encoder]
			got = outcome(func() string { return fmt.Sprint(enc.UpgradeEncoding(javaString(c.Stored))) })
		default:
			t.Fatalf("line %d: unknown op %q", line, c.Op)
		}
		counts[c.Op]++
		if got != want {
			failures++
			if failures <= 400 {
				t.Errorf("line %d: %s %s password=%s stored=%.80s\n  spring: %s\n  go:     %s", line, c.Op, c.Encoder,
					sectest.QuoteJava(javaString(c.Password)), sectest.QuoteJava(javaString(c.Stored)), want, got)
			}
		}
	}
	if failures > 400 {
		t.Errorf("%d more differences", failures-400)
	}
	for op, want := range replayOps {
		if counts[op] != want {
			t.Errorf("replay %s = %d, want %d", op, counts[op], want)
		}
	}
	t.Logf("replayed %v", counts)
}

// replayOps is the recorded fixture's size, the same on every line
// (counted 2026-12-16). A smaller map means a case was dropped.
var replayOps = map[string]int{
	"hashpw": 187, "encode": 306, "matches": 2868, "upgrade": 1064,
	"go-matches": 582, "matches-null-raw": 18, "matches-null-stored": 18, "encode-null": 18,
}
