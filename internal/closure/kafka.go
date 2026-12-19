// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/sweep"
)

// BlockFeature is a feature of a modelled framework that its pack does
// not model: an annotation attribute, a parameter shape, a configuration
// key, an application bean that customises it.
const BlockFeature = "unmodelled-feature"

// kafkaBlockers adds what rt/kafka does not model about a Kafka listener
// operation (docs/design/kafka.md section 5). The listener's annotation
// type is modelled, so without these a listener outside the slice would
// close on its code alone.
func (w *walker) kafkaBlockers(op spring.Operation) {
	ix := w.a.Ix
	if w.a.Config != nil {
		ix = w.a.Config
	}
	for _, r := range ix.KafkaListenerRefusals(op) {
		cross := w.cross
		w.cross = r.CrossCutting
		w.block(Blocker{Kind: BlockFeature, Name: r.Name, Framework: "spring-kafka",
			Where: sweep.Where{Class: r.Class, Member: r.Member}})
		w.cross = cross
	}
}
