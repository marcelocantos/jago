// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package witness

import (
	"path/filepath"
	"reflect"
	"testing"
)

// TestBootDefaults holds the default tables to the recordings they
// were taken from: the mapper Spring Boot builds when no
// spring.jackson.* property is set, on each recorded line.
func TestBootDefaults(t *testing.T) {
	fixtures := filepath.Join("..", "testdata", "fixtures")
	check := func(name string, want, got map[string]bool) {
		t.Helper()
		if !reflect.DeepEqual(want, got) {
			for k, v := range got {
				if w, ok := want[k]; !ok || w != v {
					t.Errorf("%s: %s is %v in the recording, %v (present: %v) in the table", name, k, v, w, ok)
				}
			}
			for k := range want {
				if _, ok := got[k]; !ok {
					t.Errorf("%s: %s is in the table and not in the recording", name, k)
				}
			}
		}
	}
	d, err := Load(filepath.Join(fixtures, "boot-3.5", "default", "witness-json.json"))
	if err != nil {
		t.Fatal(err)
	}
	check("3.5 SerializationFeature", bootSerialization, d.Mapper.Serialization)
	check("3.5 DeserializationFeature", bootDeserialization, d.Mapper.Deserialization)
	check("3.5 MapperFeature", bootMapperFeatures, d.Mapper.MapperFeatures)
	check("3.5 JsonGenerator.Feature", bootGenerator, d.Mapper.Generator)
	check("3.5 JsonParser.Feature", bootParser, d.Mapper.Parser)

	d, err = Load(filepath.Join(fixtures, "boot-4.0", "default", "witness-json.json"))
	if err != nil {
		t.Fatal(err)
	}
	check("4.0 SerializationFeature", boot4Serialization, d.Mapper.Serialization)
	check("4.0 DeserializationFeature", boot4Deserialization, d.Mapper.Deserialization)
	check("4.0 MapperFeature", boot4MapperFeatures, d.Mapper.MapperFeatures)
	check("4.0 DateTimeFeature", boot4DateTime, d.Mapper.DateTime)
	check("4.0 EnumFeature", boot4Enum, d.Mapper.EnumFeatures)
	check("4.0 stream write features", boot4Generator, d.Mapper.Generator)
	check("4.0 stream read features", boot4Parser, d.Mapper.Parser)
	for _, line := range []string{"4.2"} {
		d, err = Load(filepath.Join(fixtures, "boot-"+line, "default", "witness-json.json"))
		if err != nil {
			t.Fatal(err)
		}
		check(line+" SerializationFeature", boot31Serialization, d.Mapper.Serialization)
		check(line+" DeserializationFeature", boot31Deserialization, d.Mapper.Deserialization)
		check(line+" MapperFeature", boot31MapperFeatures, d.Mapper.MapperFeatures)
		check(line+" DateTimeFeature", boot31DateTime, d.Mapper.DateTime)
		check(line+" EnumFeature", boot4Enum, d.Mapper.EnumFeatures)
		check(line+" stream write features", boot4Generator, d.Mapper.Generator)
		check(line+" stream read features", boot4Parser, d.Mapper.Parser)
		if got := d.Mapper.ReadConstraints["maxStringLength"]; got != boot31MaxStringLength {
			t.Errorf("%s: maxStringLength is %d in the recording", line, got)
		}
	}
}
