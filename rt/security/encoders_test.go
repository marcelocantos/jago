// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
)

type encoderCase struct {
	Op       string  `json:"op"`
	Encoder  string  `json:"encoder"`
	Password *string `json:"password"`
	Stored   *string `json:"stored"`
	Result   string  `json:"result"`
}

func testEncoders() map[string]PasswordEncoder {
	return map[string]PasswordEncoder{
		"bcrypt":        NewBCryptPasswordEncoder(nil),
		"bcrypt(4)":     NewBCryptPasswordEncoder(&BCryptPasswordEncoderArgs{Strength: 4}),
		"bcrypt($2B,5)": NewBCryptPasswordEncoder(&BCryptPasswordEncoderArgs{Version: "$2b", Strength: 5}),
		"bcrypt($2Y,4)": NewBCryptPasswordEncoder(&BCryptPasswordEncoderArgs{Version: "$2y", Strength: 4}),
		"delegating":    CreateDelegatingPasswordEncoder(),
		"noop":          NoOpPasswordEncoderInstance(),
		"pbkdf2(v5_8)":  Pbkdf2DefaultsForSpringSecurity_v5_8(),
		"pbkdf2(v5_5)":  Pbkdf2DefaultsForSpringSecurity_v5_5(),
		"scrypt(v5_8)":  SCryptDefaultsForSpringSecurity_v5_8(),
		"scrypt(v4_1)":  SCryptDefaultsForSpringSecurity_v4_1(),
		"argon2(v5_8)":  Argon2DefaultsForSpringSecurity_v5_8(),
		"argon2(v5_2)":  Argon2DefaultsForSpringSecurity_v5_2(),
		"sha256":        NewStandardPasswordEncoder(),
		"MD5":           NewMessageDigestPasswordEncoder("MD5"),
		"SHA-1":         NewMessageDigestPasswordEncoder("SHA-1"),
		"SHA-256":       NewMessageDigestPasswordEncoder("SHA-256"),
		"MD4":           NewMd4PasswordEncoder(),
		"ldap":          NewLdapShaPasswordEncoder(),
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
// result: fixed-salt hashes byte for byte, Spring-made hashes verified
// by the Go encoders, and the outcome of matches and upgradeEncoding
// for right, wrong, malformed and null input.
func TestEncodersAgainstSpring(t *testing.T) {
	f, err := os.Open("testdata/fixtures/boot-3.5/encoders.jsonl")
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
		var c encoderCase
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			t.Fatalf("line %d: %v", line, err)
		}
		var got string
		want := c.Result
		switch c.Op {
		case "hashpw":
			got = outcome(func() string { return BCryptHashpw(javaString(c.Password), javaString(c.Stored)) })
		case "encode", "encode-null":
			enc := encoders[c.Encoder]
			got = outcome(func() string { return enc.Encode(javaArg(c.Password)) })
			if !strings.HasPrefix(want, "error: ") && !strings.HasPrefix(got, "error: ") {
				// Random salts: the Go value must have Spring's shape and
				// Spring's value must verify here (the matches lines).
				if c.Encoder != "noop" {
					got, want = shape(got), shape(want)
				}
			}
		case "matches", "matches-null-raw", "matches-null-stored":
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
			if failures <= 40 {
				t.Errorf("line %d: %s %s password=%q stored=%q\n  spring: %s\n  go:     %s", line, c.Op, c.Encoder, javaString(c.Password), javaString(c.Stored), want, got)
			}
		}
	}
	if failures > 40 {
		t.Errorf("%d more differences", failures-40)
	}
	t.Logf("replayed %v", counts)
}
