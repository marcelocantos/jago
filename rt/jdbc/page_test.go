// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/marcelocantos/jago/rt/java"
)

func TestPageMatchesSpringDataRecording(t *testing.T) {
	var rec struct {
		Pages []struct {
			Page          int    `json:"page"`
			Size          int    `json:"size"`
			Content       int    `json:"content"`
			Number        int    `json:"number"`
			GotSize       int    `json:"gotSize"`
			TotalPages    int    `json:"totalPages"`
			Property      string `json:"property"`
			Direction     string `json:"direction"`
			Ascending     bool   `json:"ascending"`
			Offset        int64  `json:"offset"`
			Total         int64  `json:"total"`
			PageSize      int64  `json:"pageSize"`
			PageNumber    int64  `json:"pageNumber"`
			TotalElements int64  `json:"totalElements"`
		} `json:"pages"`
		Rejected []struct {
			Page      int    `json:"page"`
			Size      int    `json:"size"`
			Exception string `json:"exception"`
			Message   string `json:"message"`
		} `json:"pageRejected"`
	}
	data, err := os.ReadFile("testdata/t29record/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	for _, row := range rec.Pages {
		sort := SortBy([]string{row.Property})
		if row.Direction == "DESC" {
			sort = &Sort{Orders: []Order{{Property: row.Property, Direction: "DESC"}}}
		}
		req := PageRequestOf(int32(row.Page), int32(row.Size), sort)
		list := java.NewArrayList()
		for i := 0; i < row.Content; i++ {
			list.Add("x")
		}
		page := NewPage(list, req, row.Total)
		order := sort.Orders[0]
		if order.Property != row.Property || order.Direction != row.Direction || (order.Direction == "ASC") != row.Ascending {
			t.Errorf("sort %+v: %+v", order, row)
		}
		if req.GetOffset() != row.Offset || int64(req.GetPageSize()) != row.PageSize || int64(req.GetPageNumber()) != row.PageNumber {
			t.Errorf("request %+v: %+v", req, row)
		}
		if page.GetTotalElements() != row.TotalElements || int32(page.GetTotalPages()) != int32(row.TotalPages) ||
			page.GetNumber() != int32(row.Number) || page.GetSize() != int32(row.GotSize) || int(page.GetContent().Size()) != row.Content {
			t.Errorf("page total %d pages %d number %d size %d content %d; recording %+v",
				page.GetTotalElements(), page.GetTotalPages(), page.GetNumber(), page.GetSize(), page.GetContent().Size(), row)
		}
	}
	for _, row := range rec.Rejected {
		func() {
			defer func() {
				r := recover()
				ex, ok := r.(*java.IllegalArgumentException)
				if !ok || ex.GetMessage() != row.Message || "java.lang.IllegalArgumentException" != row.Exception {
					t.Errorf("page %d size %d: got %v, recording %s %q", row.Page, row.Size, r, row.Exception, row.Message)
				}
			}()
			PageRequestOf(int32(row.Page), int32(row.Size), SortBy([]string{"id"}))
			t.Errorf("page %d size %d was accepted", row.Page, row.Size)
		}()
	}
}

// TestReversedSortIsCaught: Sort.by("id") is ascending in the
// recording. The opposite direction is a different sort.
func TestReversedSortIsCaught(t *testing.T) {
	got := SortBy([]string{"id"}).Orders[0].Direction
	if got != "ASC" {
		t.Fatalf("Sort.by(\"id\") direction %s, recording ASC", got)
	}
	if !directionFault("DESC", "ASC") {
		t.Fatal("a reversed sort was not caught")
	}
	if directionFault("ASC", "ASC") {
		t.Fatal("the recorded direction was reported as a fault")
	}
}

func directionFault(got, recorded string) bool { return got != recorded }
