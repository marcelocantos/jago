// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package child

import (
	"os"
	"strconv"
	"strings"
)

// procStamp is the starttime field of /proc/pid/stat. It identifies the
// process that currently owns pid; a reused pid has a later starttime.
func procStamp(pid int) (string, bool) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return "", false
	}
	s := string(b)
	i := strings.LastIndex(s, ")")
	if i < 0 || i+2 >= len(s) {
		return "", false
	}
	fields := strings.Fields(s[i+2:])
	// starttime is field 22; after the comm field, that is index 19.
	if len(fields) < 20 {
		return "", false
	}
	return fields[19], true
}
