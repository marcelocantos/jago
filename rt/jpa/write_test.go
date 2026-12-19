// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"testing"
)

// Hibernate 7.4.15 EntityManager on H2, each case on its own row:
//
//	find; remove; merge(same)                  ObjectDeletedException
//	persist; remove; merge(same)               ObjectDeletedException
//	find; remove; merge(detached copy, same id) OptimisticLockException
//	                                           (StaleObjectStateException)
//	merge(detached copy of a live row)         committed
//	find after remove                          null
//	remove of a managed instance               committed
//	remove of a new instance                   committed
//
// Spring Data save of a non-new entity is EntityManager.merge. Merge of
// the same removed instance is ObjectDeletedException; Spring maps
// IllegalArgumentException and ObjectDeletedException to
// InvalidDataAccessApiUsageException, which the stock controller does
// not handle. Merge of a detached copy of a removed id is
// OptimisticLockException; EntityManagerFactoryUtils maps that to
// JpaOptimisticLockingFailureException, which the stale handler catches.
// The stock stand has no find-delete-save route, so this cites that
// translation rather than an oracle recording.

func writeItems() Entity {
	return Entity{Columns: []Column{
		{Property: "id", JSON: "id", Type: "java.lang.Integer"},
		{Property: "name", JSON: "name", Type: "java.lang.String"},
		{Property: "qty", JSON: "qty", Type: "java.lang.Long"},
	}}
}

func writeTestContext() *writeContext {
	w := &writeRoute{Write: Write{Entity: writeItems()}}
	return &writeContext{w: w, byID: map[int32]*instance{}}
}

func managedItem(c *writeContext, id int32, name string) *instance {
	e := &instance{values: []any{id, name, nil}}
	c.manage(e)
	return e
}

func catchWrite(f func()) (failed failure) {
	defer func() {
		if r := recover(); r != nil {
			if v, ok := r.(failure); ok {
				failed = v
				return
			}
			panic(r)
		}
	}()
	f()
	return ""
}

func TestSaveRemovedManagedIsDeleted(t *testing.T) {
	c := writeTestContext()
	e := managedItem(c, 1, "a")
	c.delete(e)
	if got := catchWrite(func() { c.save(e) }); got != failDeleted {
		t.Fatalf("find; delete; save: got %q, want deleted", got)
	}
}

func TestPersistDeleteSaveIsDeleted(t *testing.T) {
	// persist's post-insert state is a managed instance with the
	// generated identifier; IDENTITY persist itself needs the database.
	c := writeTestContext()
	e := managedItem(c, 1, "t")
	c.delete(e)
	if got := catchWrite(func() { c.save(e) }); got != failDeleted {
		t.Fatalf("persist; delete; save: got %q, want deleted", got)
	}
}

func TestSaveDetachedCopyOfRemovedIsStale(t *testing.T) {
	c := writeTestContext()
	e := managedItem(c, 1, "a")
	c.delete(e)
	copy := &instance{values: []any{int32(1), "c", nil}}
	if got := catchWrite(func() { c.save(copy) }); got != failStale {
		t.Fatalf("find; delete; save(copy): got %q, want stale", got)
	}
}

func TestFindDeleteSaveProgram(t *testing.T) {
	c := writeTestContext()
	managedItem(c, 1, "a")
	c.w.Program = WriteProgram{Steps: []WriteStep{
		{Op: "find", Local: 0, Arg: 0, Result: -1},
		{Op: "delete", Local: 0, Arg: -1, Result: -1},
		{Op: "save", Local: 0, Arg: -1, Result: 1},
	}, Result: 1}
	if got := catchWrite(func() { c.run([]any{int32(1)}) }); got != failDeleted {
		t.Fatalf("program find; delete; save: got %q, want deleted", got)
	}
}

func TestFindDeleteSaveCopyProgram(t *testing.T) {
	c := writeTestContext()
	managedItem(c, 1, "a")
	c.w.Program = WriteProgram{Steps: []WriteStep{
		{Op: "find", Local: 0, Arg: 0, Result: -1},
		{Op: "delete", Local: 0, Arg: -1, Result: -1},
		{Op: "new", Local: 1, Arg: -1, Result: -1},
		{Op: "set", Local: 1, Arg: -1, Property: "id", Value: &WriteValue{Kind: "arg", Index: 0}, Result: -1},
		{Op: "save", Local: 1, Arg: -1, Result: 2},
	}, Result: 2}
	if got := catchWrite(func() { c.run([]any{int32(1)}) }); got != failStale {
		t.Fatalf("program find; delete; save(copy): got %q, want stale", got)
	}
}

// TestWriteStateOperations is the persistence-context transitions the
// write lane can take without a load: each cell is a Hibernate outcome
// from the probe above, so a later mismatch fails here.
func TestWriteStateOperations(t *testing.T) {
	type cell struct {
		state, op, want string
	}
	for _, tc := range []cell{
		{"managed", "save", ""},
		{"managed", "find", ""},
		{"managed", "delete", ""},
		{"managed", "mergeCopy", ""},
		{"removed", "save", "deleted"},
		{"removed", "find", "missing"},
		{"removed", "delete", ""},
		{"removed", "saveCopy", "stale"},
		{"removed", "mergeCopy", "stale"},
		{"removed", "deleteCopy", ""},
		{"transient", "delete", ""},
		{"detached", "save", ""},
		{"detached", "mergeCopy", ""},
	} {
		t.Run(tc.state+"/"+tc.op, func(t *testing.T) {
			c := writeTestContext()
			managed := managedItem(c, 1, "a")
			var operand *instance
			switch tc.state {
			case "managed":
				operand = managed
			case "removed":
				c.delete(managed)
				operand = managed
			case "transient":
				operand = &instance{values: []any{nil, "n", nil}}
			case "detached":
				operand = &instance{values: []any{int32(1), "live", nil}}
			}
			got := catchWrite(func() {
				switch tc.op {
				case "save":
					c.save(operand)
				case "saveCopy":
					c.save(&instance{values: []any{int32(1), "c", nil}})
				case "find":
					e := c.find(1)
					if e == nil {
						panic(failMissing)
					}
				case "delete":
					c.delete(operand)
				case "deleteCopy":
					c.delete(&instance{values: []any{int32(1), "c", nil}})
				case "mergeCopy":
					c.merge(&instance{values: []any{int32(1), "c", nil}})
				default:
					t.Fatalf("unknown op %s", tc.op)
				}
			})
			if string(got) != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
