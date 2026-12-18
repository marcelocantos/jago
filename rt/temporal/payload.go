// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package temporal

import (
	"fmt"
	"reflect"

	commonpb "go.temporal.io/api/common/v1"
	"go.temporal.io/sdk/converter"

	"github.com/marcelocantos/jago/rt/json"
)

// Encodings, as both SDKs write them in the payload's "encoding"
// metadata.
const (
	encodingNull = "binary/null"
	encodingJSON = "json/plain"
)

// mapperConfig is the ObjectMapper of the Java SDK's
// JacksonJsonPayloadConverter.newDefaultObjectMapper (temporal-sdk
// 1.38.0, read with javap): Jackson 2's defaults, with
// WRITE_DATES_AS_TIMESTAMPS and ADJUST_DATES_TO_CONTEXT_TIME_ZONE off,
// JavaTimeModule, Jdk8Module and field visibility ANY. It is not
// Spring's mapper. Only java.lang.String is held to fixtures so far
// (testdata/fixtures/payloads.jsonl); every other type is refused.
func mapperConfig(jdk *json.JDK) *json.Config {
	return &json.Config{
		JDK:                              jdk,
		Jackson:                          2,
		WriteDurationsAsTimestamps:       true,
		WriteDateTimestampsAsNanoseconds: true,
		WriteDatesWithContextTimeZone:    true,
		FailOnEmptyBeans:                 true,
		FailOnUnknownProperties:          true,
		AcceptFloatAsInt:                 true,
		ReadDateTimestampsAsNanoseconds:  true,
		AllowCoercionOfScalars:           true,
		TimeZone:                         "UTC",
	}
}

var stringType = &json.Type{Kind: json.KindString, Java: "java.lang.String", Class: "java.lang.String", Declared: "java.lang.String"}

// NewDataConverter is the data converter of a converted service: the
// Java SDK's DefaultDataConverter chain cut to the links a fixture
// records: null and Jackson JSON. The byte[] and protobuf links are
// absent, so such a value, or a payload in their encodings, is refused
// at runtime as it is at plan time. The JSON link writes Jackson's bytes
// through rt/json instead of encoding/json, which escapes HTML
// characters and line separators and writes supplementary characters
// raw where Jackson 2 escapes them. jdk is the binding of the JDK types
// (rt/web/webjava.JDK in generated code).
func NewDataConverter(jdk *json.JDK) (converter.DataConverter, error) {
	m, err := json.NewMapper(mapperConfig(jdk))
	if err != nil {
		return nil, fmt.Errorf("rt/temporal: payload mapper: %w", err)
	}
	return converter.NewCompositeDataConverter(
		&nullConverter{null: jdk.NullString},
		&jacksonConverter{mapper: m, null: jdk.NullString},
	), nil
}

// nullConverter is NullPayloadConverter: a nil value, and a null
// String, are binary/null with no data.
type nullConverter struct{ null string }

func (c *nullConverter) ToPayload(value any) (*commonpb.Payload, error) {
	if s, ok := value.(string); value != nil && !(ok && s == c.null) {
		return nil, nil
	}
	return &commonpb.Payload{Metadata: map[string][]byte{converter.MetadataEncoding: []byte(encodingNull)}}, nil
}

func (c *nullConverter) FromPayload(_ *commonpb.Payload, valuePtr any) error {
	v := reflect.ValueOf(valuePtr)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return fmt.Errorf("rt/temporal: reading null into %T: not a pointer", valuePtr)
	}
	if p, ok := valuePtr.(*string); ok {
		*p = c.null
		return nil
	}
	v.Elem().Set(reflect.Zero(v.Elem().Type()))
	return nil
}

func (c *nullConverter) ToString(*commonpb.Payload) string { return "null" }
func (c *nullConverter) Encoding() string                  { return encodingNull }

// jacksonConverter is JacksonJsonPayloadConverter over rt/json.
type jacksonConverter struct {
	mapper *json.Mapper
	null   string
}

func unrecorded(v any) error {
	return fmt.Errorf("rt/temporal: no recorded Temporal payload fixture for Go type %T; an operation that sends it stays on Java", v)
}

func (c *jacksonConverter) ToPayload(value any) (*commonpb.Payload, error) {
	s, ok := value.(string)
	if !ok {
		return nil, unrecorded(value)
	}
	data, err := c.mapper.Write(stringType, s)
	if err != nil {
		return nil, fmt.Errorf("rt/temporal: writing a payload: %w", err)
	}
	return &commonpb.Payload{Metadata: map[string][]byte{converter.MetadataEncoding: []byte(encodingJSON)}, Data: data}, nil
}

func (c *jacksonConverter) FromPayload(payload *commonpb.Payload, valuePtr any) error {
	p, ok := valuePtr.(*string)
	if !ok {
		return unrecorded(valuePtr)
	}
	v, err := c.mapper.Read(stringType, payload.GetData())
	if err != nil {
		return fmt.Errorf("rt/temporal: reading a payload: %w", err)
	}
	if v == nil {
		*p = c.null
		return nil
	}
	*p = v.(string)
	return nil
}

func (c *jacksonConverter) ToString(payload *commonpb.Payload) string {
	return string(payload.GetData())
}

func (c *jacksonConverter) Encoding() string { return encodingJSON }
