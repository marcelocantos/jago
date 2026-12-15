// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import "testing"

func TestSnapshotSeesBlockedExecuteBehindProtocolSetup(t *testing.T) {
	update := &Statement{Seq: 4, SQL: "UPDATE accounts SET balance = 90 WHERE id = 1"}
	insert := &Statement{Seq: 8, SQL: "INSERT INTO audit VALUES (1)"}
	p := &Proxy{conns: map[int]*conn{}}
	p.conns[1] = &conn{id: 1, curTx: &Tx{ID: 7}, pending: []pendItem{
		{kind: pendParse},
		{kind: pendBind},
		{kind: pendDescribe},
		{kind: pendExecute, st: update},
		{kind: pendSync},
		{kind: pendExecute, st: insert},
	}}
	p.conns[2] = &conn{id: 2, curTx: &Tx{ID: 8}, pending: []pendItem{
		{kind: pendParse},
		{kind: pendBind},
		{kind: pendDescribe},
		{kind: pendSync},
	}}
	query := &Statement{Seq: 3, SQL: "DELETE FROM holds WHERE id = 1"}
	p.conns[3] = &conn{id: 3, curTx: &Tx{ID: 9}, pending: []pendItem{
		{kind: pendQuery, sts: []*Statement{query}},
	}}

	s := p.Snapshot()
	got := map[int]Statement{}
	for _, st := range s.Executing {
		got[st.Tx] = st
	}
	if st, ok := got[7]; !ok || st.Seq != 4 || st.SQL != update.SQL || !st.Incomplete {
		t.Fatalf("protocol setup hid the blocked update: %+v", s.Executing)
	}
	if _, ok := got[8]; ok {
		t.Fatalf("a transaction with no submitted SQL counted as a start: %+v", s.Executing)
	}
	if st, ok := got[9]; !ok || st.SQL != query.SQL || !st.Incomplete {
		t.Fatalf("a blocked simple query was not attributed: %+v", s.Executing)
	}
	if _, ok := got[7]; ok && got[7].SQL == insert.SQL {
		t.Fatalf("a statement after Sync replaced the first blocked write: %+v", s.Executing)
	}
}
