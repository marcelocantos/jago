// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package build

import (
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/gen"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/witness"
	"github.com/marcelocantos/jago/packs"
	"github.com/marcelocantos/jago/rt/wiring"
)

// The wiring check compares the concrete class Go built with the one
// Spring recorded, not assignability to the declared type (second
// review, finding 2). Here a bean method declared to return an
// interface: Spring made one implementation, Go another; and a nested
// class spelt with '$' on one side and '.' on the other is the same.
func TestWiringCheckComparesConcreteProducts(t *testing.T) {
	t.Parallel()
	app := &appjar.App{Classes: map[string]*appjar.Entry{}, Resources: map[string][]byte{}, LibMeta: map[string][]appjar.LibFile{}, LibResources: map[string]bool{}}
	ix := &spring.Index{App: app}
	plan := &gen.WiringPlan{Universe: &spring.Universe{}}
	f := &witness.Facts{Beans: map[string]witness.Bean{
		"shape":  {Type: "demo.Circle", FactoryBean: "shapes", FactoryMethod: "shape"},
		"inner":  {Type: "demo.Outer$Inner"},
		"pooled": {Type: "com.zaxxer.hikari.HikariDataSource", FactoryBean: "hikari", FactoryMethod: "dataSource"},
		"shapes": {Type: "demo.Shapes"},
		"hikari": {Type: "org.springframework.boot.jdbc.autoconfigure.DataSourceConfiguration$Hikari"},
	}}
	model := &packs.Model{Beans: map[string]packs.ModelBean{}}
	rows := []BeanRow{
		{Name: "shape", Type: "demo.Shape", Factory: "demo.Shapes#shape", Concrete: "demo.Square"},
		{Name: "inner", Type: "demo.Outer$Inner", Concrete: "demo.Outer.Inner"},
	}
	c := &WiringCase{}
	_ = wiring.Candidate{}
	CompareBeans(c, ix, model, plan, f, rows)
	why := map[string]string{}
	for _, d := range c.Differences {
		why[d.Name] = d.Why
	}
	if !strings.Contains(why["shape"], "Spring made a demo.Circle, Go a demo.Square") {
		t.Errorf("shape: %q", why["shape"])
	}
	if _, ok := why["inner"]; ok {
		t.Errorf("inner differs: %q", why["inner"])
	}
}
