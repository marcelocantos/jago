// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package witness_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	rtjson "github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/json/witness"
)

// FACT's mapper records namingStrategy null. Court.getImageFile is
// written as image_file because that is the property name in the
// witness dump, not because a global snake-case strategy is on.
// Flipping that one property to the Java getter name imageFile changes
// the JSON key: that is the seeded fault for this channel.

const factCourt = "uk.gov.hmcts.dts.fact.model.Court"

type factImageCourt struct{ v string }

func TestFactCourtImageFileUsesTheRecordedName(t *testing.T) {
	fact := loadFactDump(t)
	if fact.Mapper.NamingStrategy != nil {
		t.Fatalf("FACT namingStrategy is %q; the recording is null", *fact.Mapper.NamingStrategy)
	}
	court := fact.Types[factCourt]
	if court == nil || court.Ser == nil {
		t.Fatal("the FACT witness has no Court serializer")
	}
	var prop *witness.SerProperty
	for i := range court.Ser.Properties {
		if court.Ser.Properties[i].Name == "image_file" {
			prop = &court.Ser.Properties[i]
			break
		}
	}
	if prop == nil || prop.Member == nil || prop.Member.Name != "getImageFile" {
		t.Fatal("Court.image_file is not recorded as getImageFile")
	}
	if got := writeFactImage(t, fact, *prop); got != `{"image_file":"photo.png"}` {
		t.Fatalf("recorded name writes %s", got)
	}
	flipped := *prop
	flipped.Name = "imageFile"
	if got := writeFactImage(t, fact, flipped); got != `{"imageFile":"photo.png"}` {
		t.Fatalf("Java getter name writes %s; the name channel did not move", got)
	}
}

func loadFactDump(t *testing.T) *witness.Dump {
	t.Helper()
	path := filepath.Join("..", "..", "..", "pilots", "fact", "facts", "reference.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var wrap struct {
		JSON witness.Dump `json:"json"`
	}
	if err := json.Unmarshal(data, &wrap); err != nil {
		t.Fatal(err)
	}
	if wrap.JSON.Format != 1 {
		t.Fatalf("FACT json dump format %d", wrap.JSON.Format)
	}
	return &wrap.JSON
}

func writeFactImage(t *testing.T, fact *witness.Dump, prop witness.SerProperty) string {
	t.Helper()
	base, err := witness.Load(filepath.Join("..", "testdata", "fixtures", "boot-3.5", "default", "witness-json.json"))
	if err != nil {
		t.Fatal(err)
	}
	court := *fact.Types[factCourt]
	court.Ser = &witness.BeanSer{Properties: []witness.SerProperty{prop}}
	court.Deser = nil
	court.Deserializer = ""
	court.DeserializerError = ""
	slim := &witness.Dump{
		Format:  1,
		Jackson: base.Jackson,
		Mapper:  base.Mapper,
		Types: map[string]*witness.TypeInfo{
			"java.lang.String": fact.Types["java.lang.String"],
			factCourt:          &court,
		},
	}
	acc := &witness.Accessors{Beans: map[string]*witness.BeanAccessors{
		factCourt: {
			GoType: reflect.TypeOf(factImageCourt{}),
			Getters: map[string]func(any) any{
				prop.Member.Key(): func(bean any) any { return bean.(factImageCourt).v },
			},
		},
	}}
	built, err := witness.Build(slim, jsontest.JDK(), acc)
	if err != nil {
		t.Fatal(err)
	}
	typ := built.Types[factCourt]
	if typ == nil || typ.Unwritable != nil {
		t.Fatalf("Court did not become writable: %v", typ)
	}
	mapper, err := rtjson.NewMapper(built.Config)
	if err != nil {
		t.Fatal(err)
	}
	out, err := mapper.Write(typ, factImageCourt{v: "photo.png"})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
