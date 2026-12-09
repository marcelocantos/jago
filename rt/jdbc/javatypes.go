// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import "github.com/marcelocantos/jago/rt/java"

// The java.time classes rt/java has, built from their ISO text. A
// class the runtime gains later (OffsetDateTime, UUID, java.util.Date)
// is registered the same way, by whoever adds it; until then, reading
// a column as one of them fails naming the class.
func init() {
	RegisterValueType("java.time.LocalDate", func(text string) any { return java.LocalDateParse(text) })
	RegisterValueType("java.time.LocalTime", func(text string) any { return java.LocalTimeParse(text) })
	RegisterValueType("java.time.LocalDateTime", func(text string) any { return java.LocalDateTimeParse(text) })
	RegisterValueType("java.time.Instant", func(text string) any { return java.InstantParse(text) })
}
