// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"math"
	"strconv"
)

type pageRequest struct{ number, size int32 }

func parsePage(number string, sizes []string) (pageRequest, bool) {
	if len(sizes) != 1 {
		return pageRequest{}, false
	}
	n, e1 := strconv.ParseInt(number, 10, 32)
	size, e2 := strconv.ParseInt(sizes[0], 10, 32)
	if e1 != nil || e2 != nil || n < 0 || size <= 0 || n*size > math.MaxInt32 {
		return pageRequest{}, false
	}
	return pageRequest{int32(n), int32(size)}, true
}

func (p pageRequest) offset() int32 { return p.number * p.size }

// PageableExecutionUtils can infer the total from a partial first page
// or a nonempty partial later page. An empty later page proves no total.
func (p pageRequest) needsCount(rows int) bool {
	return rows == int(p.size) || rows == 0 && p.number != 0
}

func (p pageRequest) response(content []object, total int64) object {
	// PageImpl compensates for a concurrent delete between the two reads.
	if len(content) > 0 && int64(p.offset())+int64(p.size) > total {
		total = int64(p.offset()) + int64(len(content))
	}
	pages := min(int64(math.MaxInt32), int64(math.Ceil(float64(total)/float64(p.size))))
	sort := object{"empty": true, "sorted": false, "unsorted": true}
	return object{
		"content": content, "empty": len(content) == 0, "first": p.number == 0, "last": int64(p.number)+1 >= pages,
		"number": p.number, "numberOfElements": len(content), "size": p.size, "sort": sort,
		"totalElements": total, "totalPages": pages,
		"pageable": object{"offset": p.offset(), "pageNumber": p.number, "pageSize": p.size, "sort": sort, "paged": true, "unpaged": false},
	}
}
