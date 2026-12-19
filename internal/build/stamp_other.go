// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package build

import (
	"fmt"
	"os"
)

// stamp is what the file system says about a file or directory without
// a change time: less than on Unix.
func stamp(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%v %d %d", st.Mode(), st.Size(), st.ModTime().UnixNano()), nil
}
