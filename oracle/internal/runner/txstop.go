// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package runner

import (
	"context"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/pgwire"
	"github.com/marcelocantos/jago/oracle/internal/project"
)

// txWatchInterval is how often a request in flight is checked for a
// transaction difference. No extra round trip to PostgreSQL is needed.
const txWatchInterval = 25 * time.Millisecond

func (r *caseRun) watchTxStarts(ctx context.Context, step model.StepInfo) (context.Context, func() bool) {
	ref := r.e.args.Reference[r.c.Name]
	if r.proxy == nil || ref == nil || ref.Error != "" || len(ref.Anomalies) != 0 || ref.TxStopStep != nil ||
		step.Index >= len(ref.Steps) {
		return ctx, func() bool { return false }
	}
	want := project.ExplicitTxStarts(ref, step.Index)
	ctx, cancel := context.WithCancel(ctx)
	found := make(chan bool, 1)
	go func() {
		tick := time.NewTicker(txWatchInterval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				found <- false
				return
			case <-tick.C:
				got := liveTxStarts(r.proxy.Snapshot(), step)
				if project.ExtraTxStart(want, got) != "" {
					cancel()
					found <- true
					return
				}
			}
		}
	}()
	return ctx, func() bool {
		cancel()
		return <-found
	}
}

func liveTxStarts(s pgwire.Snapshot, step model.StepInfo) map[string]int {
	var c model.Case
	for _, tx := range s.Txs {
		if tx.Implicit || tx.BeginSeq < step.SeqStart {
			continue
		}
		t := model.Tx{ID: tx.ID, Step: step.Index, Statements: tx.Statements}
		for _, st := range s.Executing {
			if st.Tx == t.ID {
				t.Statements = append(t.Statements, st.Seq)
			}
		}
		c.Tx = append(c.Tx, t)
	}
	for _, st := range append(s.Statements, s.Executing...) {
		c.SQL = append(c.SQL, model.Statement{Seq: st.Seq, SQL: st.SQL})
	}
	return project.ExplicitTxStarts(&c, step.Index)
}
