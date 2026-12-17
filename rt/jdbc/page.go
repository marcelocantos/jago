// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import "github.com/marcelocantos/jago/rt/java"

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
// what Spring Data Commons 4.2.0 returned for Sort.by("id").
func SortBy(props []string) *Sort {
	s := &Sort{}
	for _, p := range props {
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

// NewPage is the PageImpl(List, Pageable, long) constructor. When the
// page's offset plus the content's size is greater than total, the
// total becomes that sum: recorded for a page of content and a total
// of zero, and for the pages where the passed total already covered
// the content.
func NewPage(content java.List, pageable Pageable, total int64) *PageImpl {
	n := int64(0)
	if content != nil {
		n = int64(content.Size())
	}
	offset := int64(0)
	if pageable != nil {
		offset = pageable.GetOffset()
	}
	if n > 0 && offset+n > total {
		total = offset + n
	}
	return &PageImpl{content: content, page: pageable, total: total}
}

func (p *PageImpl) GetContent() java.List   { return p.content }
func (p *PageImpl) GetNumber() int32        { return p.page.GetPageNumber() }
func (p *PageImpl) GetSize() int32          { return p.page.GetPageSize() }
func (p *PageImpl) GetTotalElements() int64 { return p.total }
func (p *PageImpl) GetTotalPages() int32 {
	size := int64(p.GetSize())
	if p.total == 0 || size == 0 {
		return 0
	}
	return int32((p.total + size - 1) / size)
}
