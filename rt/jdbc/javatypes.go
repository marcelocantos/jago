// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import "github.com/marcelocantos/jago/rt/java"

// The JDK value classes a column can be read as, built from the text
// Java's own toString or parse methods use. A class rt/java gains
// later is registered the same way, by whoever adds it; until then,
// reading a column as one fails naming the class.
func init() {
	RegisterValueType("java.time.LocalDate", func(text string) any { return java.LocalDateParse(text) })
	RegisterValueType("java.time.LocalTime", func(text string) any { return java.LocalTimeParse(text) })
	RegisterValueType("java.time.LocalDateTime", func(text string) any { return java.LocalDateTimeParse(text) })
	RegisterValueType("java.time.Instant", func(text string) any { return java.InstantParse(text) })
	RegisterValueType("java.time.OffsetDateTime", func(text string) any { return java.OffsetDateTimeParse(text) })
	RegisterValueType("java.util.UUID", func(text string) any { return java.UUIDFromString(text) })
}
