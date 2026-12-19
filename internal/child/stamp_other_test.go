// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

//go:build !darwin && !linux

package child

func procStamp(int) (string, bool) { return "", false }
