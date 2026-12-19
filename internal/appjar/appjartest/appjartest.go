// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package appjartest builds the smallest Boot archives that appjar loads,
// for tests of what is decided from duplicated classes.
package appjartest

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"sort"
	"strings"
	"testing"
)

// ClassBytes builds the smallest class file the parser accepts, with the
// given internal name. note is a constant-pool string, so two calls with
// different notes give two different bodies of one class.
func ClassBytes(name, note string) []byte { return build(name, "", note) }

// NestedClassBytes is ClassBytes for a member class: its InnerClasses
// attribute says it is a static member of outer, as javac writes it.
func NestedClassBytes(name, outer, note string) []byte { return build(name, outer, note) }

func build(name, outer, note string) []byte {
	var b bytes.Buffer
	u2 := func(v int) { binary.Write(&b, binary.BigEndian, uint16(v)) }
	u4 := func(v int) { binary.Write(&b, binary.BigEndian, uint32(v)) }
	utf := func(s string) { b.WriteByte(1); u2(len(s)); b.WriteString(s) }
	b.Write([]byte{0xCA, 0xFE, 0xBA, 0xBE})
	u2(0)
	u2(52)
	if outer == "" {
		u2(6)
	} else {
		u2(9)
	}
	utf(name)
	b.WriteByte(7)
	u2(1)
	utf("java/lang/Object")
	b.WriteByte(7)
	u2(3)
	utf(note)
	if outer != "" {
		utf(outer)
		b.WriteByte(7)
		u2(6)
		utf("InnerClasses")
	}
	u2(0x21)
	u2(2)
	u2(4)
	u2(0)
	u2(0)
	u2(0)
	if outer == "" {
		u2(0)
		return b.Bytes()
	}
	u2(1)
	u2(8)
	u4(10)
	u2(1)
	u2(2)
	u2(7)
	u2(0)
	u2(0x0009)
	return b.Bytes()
}

// ZipBytes packs files into a zip, entries in the given order. A name may
// appear in order more than once only if the caller writes the zip itself.
func ZipBytes(t *testing.T, files map[string][]byte, order []string) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, name := range order {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(files[name])
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// Jar packs the class files (and any other entries) of one library.
func Jar(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var names []string
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	return ZipBytes(t, entries, names)
}

// BootArchive packs libs as BOOT-INF/lib/lib<a,b,..>.jar of a Boot archive
// whose classpath.idx lists them in that order. With indexed false there
// is no index: the order of the libraries is the archive's, unstated.
func BootArchive(t *testing.T, indexed bool, libs ...map[string][]byte) []byte {
	t.Helper()
	files := map[string][]byte{}
	var order []string
	var idx strings.Builder
	for i, lib := range libs {
		name := "BOOT-INF/lib/lib" + string(rune('a'+i)) + ".jar"
		files[name] = Jar(t, lib)
		order = append(order, name)
		idx.WriteString("- \"" + name + "\"\n")
	}
	if indexed {
		files["BOOT-INF/classpath.idx"] = []byte(idx.String())
		order = append(order, "BOOT-INF/classpath.idx")
	}
	return ZipBytes(t, files, order)
}
