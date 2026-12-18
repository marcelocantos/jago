// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import "io/fs"

// Messages is a message source over a class path, for code outside the
// renderer that resolves the same bundles (form binding, rt/form).
type Messages struct{ m *messages }

// LoadMessages reads basename*.properties from classpath. fallback is
// the JVM's default locale, consulted for a locale with no bundle of
// its own.
func LoadMessages(classpath fs.FS, basename, fallback string) (*Messages, error) {
	m, err := loadMessages(classpath, basename, fallback)
	if err != nil {
		return nil, err
	}
	return &Messages{m}, nil
}

// Lookup is the message of a key for a locale.
func (m *Messages) Lookup(key, locale string) (string, bool) {
	for _, b := range m.m.chain(locale) {
		if v, ok := b[key]; ok {
			return v, true
		}
	}
	return "", false
}
