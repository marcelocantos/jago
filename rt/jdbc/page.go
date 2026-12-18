// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
)

// Sort, Pageable, PageRequest and PageImpl are the Spring Data types
// the JDBC repositories use while paging. The numbers are Spring Data
// Commons 4.2.0 as recorded in testdata/t29record/recorded.json.
//
// Not modelled, so a call stays on Java: Sort.by(Direction, ...),
// Sort.unsorted, Pageable.getSort, Pageable.next, PageRequest.of(int,
// int), Page.map, and every other member of these types.

// Order is one Sort.Order. Direction is the enum name Spring prints
// ("ASC" or "DESC").
type Order struct {
	Property  string
	Direction string
}

// Sort is org.springframework.data.domain.Sort.
type Sort struct {
	Orders []Order
}

// SortBy is Sort.by(String...). Each property is ascending: that is
// what Spring Data Commons 4.2.0 returned for Sort.by("id"). A null
// array, and a null, empty or blank property, are the
// IllegalArgumentExceptions it threw (recorded: "sortBy"). An empty
// array is Sort.unsorted().
func SortBy(props []string) *Sort {
	if props == nil {
		panic(java.NewIllegalArgumentException("Properties must not be null"))
	}
	s := &Sort{}
	for _, p := range props {
		if p == java.NullString || strings.TrimSpace(p) == "" {
			panic(java.NewIllegalArgumentException("Property must not be null or empty"))
		}
		s.Orders = append(s.Orders, Order{Property: p, Direction: "ASC"})
	}
	return s
}

// Pageable is org.springframework.data.domain.Pageable, for the two
// reads the JDBC repositories make.
type Pageable interface {
	GetPageNumber() int32
	GetPageSize() int32
	GetOffset() int64
}

// PageRequest is org.springframework.data.domain.PageRequest.
type PageRequest struct {
	number int32
	size   int32
	sort   *Sort
}

// PageRequestOf is PageRequest.of(int, int, Sort). A negative page or
// a size below one is the IllegalArgumentException Spring threw.
func PageRequestOf(page, size int32, sort *Sort) *PageRequest {
	if sort == nil {
		panic(java.NewIllegalArgumentException("Sort must not be null"))
	}
	if page < 0 {
		panic(java.NewIllegalArgumentException("Page index must not be less than zero"))
	}
	if size < 1 {
		panic(java.NewIllegalArgumentException("Page size must not be less than one"))
	}
	return &PageRequest{number: page, size: size, sort: sort}
}

func (p *PageRequest) GetPageNumber() int32 { return p.number }
func (p *PageRequest) GetPageSize() int32   { return p.size }
func (p *PageRequest) GetOffset() int64     { return int64(p.number) * int64(p.size) }
func (p *PageRequest) Sort() *Sort          { return p.sort }

// Page is org.springframework.data.domain.Page, for the getters the
// mappers call.
type Page interface {
	GetContent() java.List
	GetNumber() int32
	GetSize() int32
	GetTotalElements() int64
	GetTotalPages() int32
}

// PageImpl is org.springframework.data.domain.PageImpl.
type PageImpl struct {
	content java.List
	page    Pageable
	total   int64
}

// NewPage is the PageImpl(List, Pageable, long) constructor. Null
// content or a null pageable is an IllegalArgumentException. The total
// is the one passed, unless the content is not empty and the page's
// offset plus its page size exceeds that total (the page is the last,
// short one): then it is the offset plus the content's size. The
// content is an unmodifiable copy. All of it is Spring Data Commons
// 4.2.0 as recorded ("pages", "pageBuild", "pageContent").
func NewPage(content java.List, pageable Pageable, total int64) *PageImpl {
	if content == nil {
		panic(java.NewIllegalArgumentException("Content must not be null"))
	}
	if pageable == nil {
		panic(java.NewIllegalArgumentException("Pageable must not be null"))
	}
	n := int64(content.Size())
	if n > 0 && pageable.GetOffset()+int64(pageable.GetPageSize()) > total {
		total = pageable.GetOffset() + n
	}
	return &PageImpl{content: java.CollectionsUnmodifiableList(java.NewArrayListOf(content)), page: pageable, total: total}
}

func (p *PageImpl) GetContent() java.List   { return p.content }
func (p *PageImpl) GetNumber() int32        { return p.page.GetPageNumber() }
func (p *PageImpl) GetSize() int32          { return p.page.GetPageSize() }
func (p *PageImpl) GetTotalElements() int64 { return p.total }

// GetTotalPages is 1 for a page size of zero and otherwise the ceiling
// of the total over the size (0 for a total of 0): recorded
// ("pages", "pageSizeZero").
func (p *PageImpl) GetTotalPages() int32 {
	size := int64(p.GetSize())
	if size == 0 {
		return 1
	}
	return int32((p.total + size - 1) / size)
}
