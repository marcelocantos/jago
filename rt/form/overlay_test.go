// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package form_test

import (
	"io/fs"
	"testing/fstest"
)

// overlay is a class path with text appended to one file.
type overlay struct {
	fs.FS
	name, extra string
}

func (o overlay) Open(name string) (fs.File, error) {
	if name != o.name {
		return o.FS.Open(name)
	}
	data, err := fs.ReadFile(o.FS, name)
	if err != nil {
		return nil, err
	}
	return fstest.MapFS{name: {Data: append(data, o.extra...)}}.Open(name)
}
