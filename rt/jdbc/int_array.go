// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"strconv"
	"strings"
)

// SetIntArray binds a one-dimensional, non-null int4[] of non-null
// entity IDs for Hibernate's PostgreSQL collection loader. As with
// SetInt, send text with an explicit PostgreSQL type.
func (p *PreparedStatement) SetIntArray(index int32, ids []int32) {
	const oidInt4Array = 1007
	var b strings.Builder
	b.WriteByte('{')
	for i, id := range ids {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatInt(int64(id), 10))
	}
	b.WriteByte('}')
	p.bindString(index, b.String(), oidInt4Array, "int4[]")
}
