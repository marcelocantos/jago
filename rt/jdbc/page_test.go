// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
)

// pageRecording is testdata/t29record/recorded.json: Spring Data
// Commons 4.2.0's Sort and PageImpl on the JVM.
type pageRecording struct {
	Pages []struct {
		Page          int32  `json:"page"`
		Size          int32  `json:"size"`
		Property      string `json:"property"`
		Direction     string `json:"direction"`
		Offset        int64  `json:"offset"`
		Total         int64  `json:"total"`
		Content       int    `json:"content"`
		Number        int32  `json:"number"`
		GotSize       int32  `json:"gotSize"`
		TotalElements int64  `json:"totalElements"`
		TotalPages    int32  `json:"totalPages"`
	} `json:"pages"`
	SizeZero []struct {
		Content       int   `json:"content"`
		Total         int64 `json:"total"`
		Size          int32 `json:"size"`
		TotalElements int64 `json:"totalElements"`
		TotalPages    int32 `json:"totalPages"`
	} `json:"pageSizeZero"`
	Rejected []struct {
		Page      int32  `json:"page"`
		Size      int32  `json:"size"`
		Exception string `json:"exception"`
		Message   string `json:"message"`
	} `json:"pageRejected"`
	SortBy []struct {
		Props   *[]*string `json:"props"`
		Outcome string     `json:"outcome"`
		Message string     `json:"message"`
		Orders  string     `json:"orders"`
	} `json:"sortBy"`
	Build []struct {
		What    string `json:"what"`
		Outcome string `json:"outcome"`
		Message string `json:"message"`
	} `json:"pageBuild"`
	Content struct {
		AfterSourceGrew int    `json:"afterSourceGrew"`
		Add             string `json:"add"`
	} `json:"pageContent"`
}

func loadPageRecording(t *testing.T) *pageRecording {
	t.Helper()
	data, err := os.ReadFile("testdata/t29record/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	rec := &pageRecording{}
	if err := json.Unmarshal(data, rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

// expectIAE runs f and returns the message of the
// IllegalArgumentException it panics with, "" if it does not panic, and
// the other panic's text if it panics otherwise.
func expectIAE(f func()) (outcome, message string) {
	defer func() {
		r := recover()
		switch ex := r.(type) {
		case nil:
		case *java.IllegalArgumentException:
			outcome, message = "java.lang.IllegalArgumentException", ex.GetMessage()
		default:
			outcome, message = "panic", fmt.Sprint(r)
		}
	}()
	f()
	return "accepted", ""
}

// TestPageMatchesSpringDataRecording builds every recorded page and
// compares the totals, which differ between the formulas that agree on
// the common cases: Spring Data sets total to offset+content only when
// the content is not empty and offset+pageSize exceeds the total passed.
func TestPageMatchesSpringDataRecording(t *testing.T) {
	rec := loadPageRecording(t)
	if len(rec.Pages) < 100 {
		t.Fatalf("only %d recorded pages", len(rec.Pages))
	}
	for _, row := range rec.Pages {
		if row.Direction != "ASC" {
			// Sort.by(Direction, ...) is not modelled (page.go).
			continue
		}
		sort := SortBy([]string{row.Property})
		req := PageRequestOf(row.Page, row.Size, sort)
		list := java.NewArrayList()
		for i := 0; i < row.Content; i++ {
			list.Add("x")
		}
		page := NewPage(list, req, row.Total)
		if req.GetOffset() != row.Offset {
			t.Errorf("%+v: offset %d", row, req.GetOffset())
		}
		if order := sort.Orders[0]; order.Property != row.Property || order.Direction != row.Direction {
			t.Errorf("%+v: sort %+v", row, order)
		}
		if page.GetTotalElements() != row.TotalElements || page.GetTotalPages() != row.TotalPages ||
			page.GetNumber() != row.Number || page.GetSize() != row.GotSize || int(page.GetContent().Size()) != row.Content {
			t.Errorf("page %d size %d content %d total %d: got total %d pages %d number %d size %d; Spring %+v",
				row.Page, row.Size, row.Content, row.Total, page.GetTotalElements(), page.GetTotalPages(), page.GetNumber(), page.GetSize(), row)
		}
	}
	for _, row := range rec.Rejected {
		outcome, message := expectIAE(func() { PageRequestOf(row.Page, row.Size, SortBy([]string{"id"})) })
		if outcome != row.Exception || message != row.Message {
			t.Errorf("page %d size %d: %s %q; Spring %s %q", row.Page, row.Size, outcome, message, row.Exception, row.Message)
		}
	}
}

// TestSortByMatchesSpringData: every recorded Sort.by(String...) call,
// including the properties and arrays Spring Data rejects.
func TestSortByMatchesSpringData(t *testing.T) {
	rec := loadPageRecording(t)
	if len(rec.SortBy) < 8 {
		t.Fatalf("only %d recorded Sort.by calls", len(rec.SortBy))
	}
	for _, row := range rec.SortBy {
		var props []string
		hasNull := false
		if row.Props != nil {
			props = make([]string, 0, 1) // an empty Java array is not null
			for _, p := range *row.Props {
				if p == nil {
					hasNull = true
					props = append(props, java.NullString)
				} else {
					props = append(props, *p)
				}
			}
		}
		var sort *Sort
		outcome, message := expectIAE(func() { sort = SortBy(props) })
		if outcome != row.Outcome || message != row.Message {
			t.Errorf("Sort.by(%v) null=%v: %s %q; Spring %s %q", props, hasNull, outcome, message, row.Outcome, row.Message)
			continue
		}
		var orders []string
		if sort != nil {
			for _, o := range sort.Orders {
				orders = append(orders, o.Property+":"+o.Direction)
			}
		}
		if got := strings.Join(orders, ","); got != row.Orders {
			t.Errorf("Sort.by(%v): orders %q; Spring %q", props, got, row.Orders)
		}
	}
}

// TestPageBuildMatchesSpringData: what PageRequest.of and the PageImpl
// constructor reject, and what getContent returns.
func TestPageBuildMatchesSpringData(t *testing.T) {
	rec := loadPageRecording(t)
	req := PageRequestOf(0, 20, SortBy([]string{"id"}))
	builds := map[string]func(){
		"null sort":      func() { PageRequestOf(0, 20, nil) },
		"null content":   func() { NewPage(nil, req, 0) },
		"null pageable":  func() { NewPage(java.ListOf([]any{"a"}), nil, 1) },
		"negative total": func() { NewPage(java.ListOf([]any{"a"}), req, -1) },
	}
	for _, row := range rec.Build {
		build := builds[row.What]
		if build == nil {
			t.Fatalf("no build for %q", row.What)
		}
		outcome, message := expectIAE(build)
		if row.Outcome == "accepted" {
			if outcome != "accepted" {
				t.Errorf("%s: %s %q; Spring accepted it (%s)", row.What, outcome, message, row.Message)
			}
			continue
		}
		if outcome != row.Outcome || message != row.Message {
			t.Errorf("%s: %s %q; Spring %s %q", row.What, outcome, message, row.Outcome, row.Message)
		}
	}
	if len(rec.Build) != len(builds) {
		t.Errorf("%d recorded builds, %d tested", len(rec.Build), len(builds))
	}

	source := java.NewArrayListOf(java.ListOf([]any{"a", "b"}))
	page := NewPage(source, req, 2)
	source.Add("c")
	if got := int(page.GetContent().Size()); got != rec.Content.AfterSourceGrew {
		t.Errorf("content grew with the list it was built from: %d; Spring %d", got, rec.Content.AfterSourceGrew)
	}
	add := func() { page.GetContent().Add("z") }
	func() {
		defer func() {
			r := recover()
			if _, ok := r.(*java.UnsupportedOperationException); !ok || rec.Content.Add != "java.lang.UnsupportedOperationException" {
				t.Errorf("adding to getContent: %v; Spring %s", r, rec.Content.Add)
			}
		}()
		add()
	}()
}

// zeroSizePageable is a Pageable whose page size is zero, as the
// recording's anonymous one is.
type zeroSizePageable struct{}

func (zeroSizePageable) GetPageNumber() int32 { return 0 }
func (zeroSizePageable) GetPageSize() int32   { return 0 }
func (zeroSizePageable) GetOffset() int64     { return 0 }

// TestPageOfSizeZeroMatchesSpringData: Spring Data's getTotalPages is 1
// for a page size of zero, whatever the total, and the ceiling of total
// over size otherwise.
func TestPageOfSizeZeroMatchesSpringData(t *testing.T) {
	rec := loadPageRecording(t)
	if len(rec.SizeZero) != 4 {
		t.Fatalf("%d recorded size-zero pages, want 4", len(rec.SizeZero))
	}
	for _, row := range rec.SizeZero {
		list := java.NewArrayList()
		for i := 0; i < row.Content; i++ {
			list.Add("x")
		}
		page := NewPage(list, zeroSizePageable{}, row.Total)
		if page.GetSize() != row.Size || page.GetTotalElements() != row.TotalElements || page.GetTotalPages() != row.TotalPages {
			t.Errorf("content %d total %d: size %d elements %d pages %d; Spring %+v",
				row.Content, row.Total, page.GetSize(), page.GetTotalElements(), page.GetTotalPages(), row)
		}
	}
}
