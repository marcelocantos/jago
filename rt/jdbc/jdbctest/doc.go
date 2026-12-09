// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package jdbctest replays scenarios through rt/jdbc and rt/tx and
// compares them with fixtures recorded from real Spring. It builds the
// Go beans over the database of rt/jdbc/jdbctest/harness, gives a
// scenario the counterpart of the recorder's context, and encodes Go
// values the way the recorder encodes Java values.
package jdbctest

import "github.com/marcelocantos/jago/rt/jdbc/jdbctest/harness"

// The harness types and functions the scenario tests use.
type (
	Fixture    = harness.Fixture
	Step       = harness.Step
	Value      = harness.Value
	Exception  = harness.Exception
	Entry      = harness.Entry
	Transcript = harness.Transcript
	Postgres   = harness.Postgres
	Peer       = harness.Peer
)

// Zone is the default time zone of the JVM that recorded the fixtures.
const Zone = harness.Zone

var (
	Diff          = harness.Diff
	ReadFixture   = harness.ReadFixture
	Recorded      = harness.Recorded
	TestdataDir   = harness.TestdataDir
	FixtureDir    = harness.FixtureDir
	FixturePath   = harness.FixturePath
	StartPostgres = harness.StartPostgres
)
