// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"fmt"
	"sort"
)

// UnsupportedError reports a Boot feature this package does not implement.
type UnsupportedError struct {
	Feature string // the feature, as Boot names it
	Detail  string
}

func (e *UnsupportedError) Error() string {
	if e.Detail == "" {
		return "config: unsupported Spring Boot feature: " + e.Feature
	}
	return "config: unsupported Spring Boot feature: " + e.Feature + ": " + e.Detail
}

func unsupported(feature, detail string) error {
	return &UnsupportedError{Feature: feature, Detail: detail}
}

// InactiveAccessError is Boot's InactiveConfigDataAccessException: a
// document that does not apply holds a property that loading had to read.
type InactiveAccessError struct {
	Source   string // the property source
	Resource string // the resource it was loaded from, if any
	Property string
}

func (e *InactiveAccessError) Error() string {
	msg := "config: Inactive property source '" + e.Source
	if e.Resource != "" {
		msg += "' imported from location '" + e.Resource
	}
	return msg + "' cannot contain property '" + e.Property + "'"
}

// errorf is an error from Boot's startup, with Boot's wording where it
// helps.
func errorf(format string, args ...any) error {
	return fmt.Errorf("config: "+format, args...)
}

func asErr[T error](err error, target *T) bool { return errors.As(err, target) }

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
