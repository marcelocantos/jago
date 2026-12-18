// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"bufio"
	"bytes"
	"encoding/base64"
	stdjson "encoding/json"
	"os"
	"testing"
	"time"

	commonpb "go.temporal.io/api/common/v1"
	"go.temporal.io/sdk/converter"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// The values of Recorder.payloadCases (testdata/recorder), in this
// package's encoding: a String is a Go string, null is java.NullString.
var payloadValues = map[string]string{
	"string-plain":           "sample",
	"string-empty":           "",
	"string-html":            "a<b>&c'd\"e/f\\g",
	"string-line-separators": "x y z",
	"string-controls":        "\u0000\u0001\b\t\n\f\r\u001f\u007f\u0080\u009f",
	"string-non-ascii":       "é ü ñ 中文 עברית",
	"string-supplementary":   "\U0001F600 \U0001D11E",
	"string-null":            java.NullString,
}

type payloadFixture struct {
	Case     string            `json:"case"`
	JavaType string            `json:"java_type"`
	Metadata map[string]string `json:"metadata"`
	Data     string            `json:"data"`
	Proto    string            `json:"proto"`
}

func readPayloadFixtures(t *testing.T) []payloadFixture {
	t.Helper()
	f, err := os.Open("testdata/fixtures/payloads.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []payloadFixture
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var p payloadFixture
		if err := stdjson.Unmarshal(sc.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(out) != len(payloadValues) {
		t.Fatalf("fixture has %d cases, the test knows %d", len(out), len(payloadValues))
	}
	return out
}

func b64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Every payload the JVM's DefaultDataConverter wrote is the payload
// rt/temporal writes for the same value, byte for byte, and reads back
// to that value.
func TestPayloadsMatchJVM(t *testing.T) {
	dc, err := NewDataConverter(webjava.JDK())
	if err != nil {
		t.Fatal(err)
	}
	for _, fx := range readPayloadFixtures(t) {
		value, ok := payloadValues[fx.Case]
		if !ok {
			t.Fatalf("no Go value for case %s", fx.Case)
		}
		t.Run(fx.Case, func(t *testing.T) {
			got, err := dc.ToPayload(value)
			if err != nil {
				t.Fatal(err)
			}
			for k, v := range fx.Metadata {
				if want := b64(t, v); !bytes.Equal(got.Metadata[k], want) {
					t.Errorf("metadata %s: got %q, JVM wrote %q", k, got.Metadata[k], want)
				}
			}
			if len(got.Metadata) != len(fx.Metadata) {
				t.Errorf("metadata keys: got %d, JVM wrote %d", len(got.Metadata), len(fx.Metadata))
			}
			if want := b64(t, fx.Data); !bytes.Equal(got.Data, want) {
				t.Errorf("data: got %q, JVM wrote %q", got.Data, want)
			}
			wire, err := proto.MarshalOptions{Deterministic: true}.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if want := b64(t, fx.Proto); !bytes.Equal(wire, want) {
				t.Errorf("payload proto: got %x, JVM wrote %x", wire, want)
			}

			var back string
			javaPayload := &commonpb.Payload{}
			if err := proto.Unmarshal(b64(t, fx.Proto), javaPayload); err != nil {
				t.Fatal(err)
			}
			if err := dc.FromPayload(javaPayload, &back); err != nil {
				t.Fatal(err)
			}
			if back != value {
				t.Errorf("reading the JVM's payload: got %q, want %q", back, value)
			}
		})
	}
}

// Go's own JSON converter is what a naive port would use. It does not
// write Jackson's bytes; this pins the reason rt/temporal has its own.
func TestStockGoConverterDiffersFromJVM(t *testing.T) {
	stock := converter.GetDefaultDataConverter()
	for _, fx := range readPayloadFixtures(t) {
		if fx.Case != "string-html" {
			continue
		}
		got, err := stock.ToPayload(payloadValues[fx.Case])
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(got.Data, b64(t, fx.Data)) {
			t.Fatalf("the stock Go converter now writes Jackson's bytes for %s; revisit docs/design/temporal.md section 6", fx.Case)
		}
	}
}

// A value of a type with no recorded fixture is refused by name.
func TestPayloadUnrecordedTypeRefused(t *testing.T) {
	dc, err := NewDataConverter(webjava.JDK())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dc.ToPayload(int32(7)); err == nil {
		t.Fatal("an int was encoded without a recorded fixture")
	} else if want := "int32"; !bytes.Contains([]byte(err.Error()), []byte(want)) {
		t.Fatalf("refusal does not name the type: %v", err)
	}
}

// Only the recorded types cross: byte arrays and protobuf messages,
// which the Java SDK's chain has converters for and no fixture records,
// are refused at runtime as at plan time, in both directions.
func TestPayloadUnrecordedConvertersAbsent(t *testing.T) {
	dc, err := NewDataConverter(webjava.JDK())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []any{[]byte{1, 2}, &commonpb.Payload{}, durationpb.New(time.Second)} {
		if p, err := dc.ToPayload(v); err == nil {
			t.Errorf("%T was encoded as %s", v, p.GetMetadata()[converter.MetadataEncoding])
		}
	}
	for _, enc := range []string{"binary/plain", "json/protobuf", "binary/protobuf"} {
		var s string
		p := &commonpb.Payload{Metadata: map[string][]byte{converter.MetadataEncoding: []byte(enc)}, Data: []byte(`"x"`)}
		if err := dc.FromPayload(p, &s); err == nil {
			t.Errorf("a %s payload was decoded as %q", enc, s)
		}
	}
}
