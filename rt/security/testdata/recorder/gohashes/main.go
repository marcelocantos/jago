// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command gohashes writes rt/security/testdata/encoders/go-hashes.txt:
// a hash made by each of this pack's password encoders for each
// committed password. The recorder asks real Spring to verify every one
// of them (with the password and with a wrong one), so the fixtures
// hold Spring's verdict on hashes Go made, not only Go's verdict on
// hashes Spring made. The file is an input: it is regenerated only on
// purpose, and the encoders must be recorded again afterwards.
//
//	GOWORK=off go run ./rt/security/testdata/recorder/gohashes
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

func main() {
	dir := filepath.Join("rt", "security", "testdata", "encoders")
	if err := run(dir); err != nil {
		fmt.Fprintln(os.Stderr, "gohashes:", err)
		os.Exit(1)
	}
}

func run(dir string) error {
	// Encoding is the same on every line for a non-null password.
	if err := security.UseVersion("6.5.11"); err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(dir, "passwords.txt"))
	if err != nil {
		return err
	}
	defer f.Close()
	var passwords []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lits, err := sectest.SplitJavaLiterals(strings.TrimSpace(sc.Text()))
		if err != nil {
			return err
		}
		passwords = append(passwords, lits...)
	}
	names := []string{"bcrypt", "bcrypt(4)", "bcrypt($2B,5)", "bcrypt($2Y,4)", "delegating", "noop", "pbkdf2(v5_8)", "pbkdf2(v5_5)",
		"scrypt(v5_8)", "scrypt(v4_1)", "argon2(v5_8)", "argon2(v5_2)", "sha256", "MD5", "SHA-1", "SHA-256", "MD4", "ldap"}
	encoders := map[string]security.PasswordEncoder{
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
	var b strings.Builder
	b.WriteString("# Hashes this pack's encoders made (gohashes): encoder, password, hash.\n")
	for _, name := range names {
		for _, p := range passwords {
			hash, ok := encode(encoders[name], p)
			if !ok {
				continue
			}
			fmt.Fprintf(&b, "%s\t%s\t%s\n", sectest.QuoteJava(name), sectest.QuoteJava(p), sectest.QuoteJava(hash))
		}
	}
	return os.WriteFile(filepath.Join(dir, "go-hashes.txt"), []byte(b.String()), 0o644)
}

// encode returns the hash, or false when the encoder refuses the
// password (BCrypt over 72 bytes).
func encode(e security.PasswordEncoder, p string) (hash string, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return e.Encode(p), true
}
