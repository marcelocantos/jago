// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
)

// TestBCryptStrengthIsTheRoundCount locks the cost parameter. Spring
// Security 7.2.0's BCryptPasswordEncoder rejects 3 and 32 with
// IllegalArgumentException "Bad strength", and accepts 4 and 10: a
// hash of "password" matches, and "passwordx" does not (measured
// 2026-12-16 against spring-security-crypto-7.2.0.jar). This pack's
// constructor has the same bounds. Cost 4 is the lowest both sides
// accept. Cost 10 is one full-cost case, not a different algorithm.
func TestBCryptStrengthIsTheRoundCount(t *testing.T) {
	if err := security.UseVersion("7.2.0"); err != nil {
		t.Fatal(err)
	}
	checkStrength(t, 4, "$2a$04$")
	checkStrength(t, 10, "$2a$10$")
	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Error("strength 3 was accepted")
				return
			}
			if !strings.Contains(strings.ToLower(stringify(r)), "bad strength") {
				t.Errorf("strength 3 panicked %v", r)
			}
		}()
		security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Strength: 3})
	}()
}

func stringify(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	if e, ok := v.(interface{ Error() string }); ok {
		return e.Error()
	}
	return ""
}

func checkStrength(t *testing.T, strength int32, prefix string) {
	t.Helper()
	enc := security.NewBCryptPasswordEncoder(&security.BCryptPasswordEncoderArgs{Strength: strength})
	hash := enc.Encode("password")
	if hash == java.NullString || strings.HasPrefix(hash, "error:") {
		t.Fatalf("strength %d encode: %s", strength, hash)
	}
	if !strings.HasPrefix(hash, prefix) {
		t.Fatalf("strength %d hash %s, want prefix %s", strength, hash, prefix)
	}
	if !enc.Matches("password", hash) {
		t.Fatalf("strength %d rejected the password it encoded", strength)
	}
	if enc.Matches("passwordx", hash) {
		t.Fatalf("strength %d accepted a different password", strength)
	}
}
