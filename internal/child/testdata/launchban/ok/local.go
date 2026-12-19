// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package allowed

func Command(name string, arg ...string) {}

func Start() {}

func localNames() {
	Command("true")
	Start()
}
