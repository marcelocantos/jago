// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package json is jago's stand-in for Jackson as Spring MVC uses it:
// MappingJackson2HttpMessageConverter over the application's
// ObjectMapper. It does not introspect classes. The witness asks the
// real ObjectMapper, at build time, what it resolved for each type, and
// generated code hands that to this package as Type descriptors with
// accessor functions over the translated structs. From there this
// package produces the text Jackson writes and accepts the input
// Jackson accepts, with Jackson's messages for what it rejects.
//
// It is held to fixtures recorded from real Jackson under Spring Boot
// (testdata/fixtures); README.md says what is implemented, what is
// refused by name, and what the generator and the witness must supply.
package json

import (
	"fmt"
	"reflect"
	"time"
)

// Config is the configuration of the application's ObjectMapper, as
// the witness read it. The field names are Jackson's feature names;
// BootDefaults returns the values Spring Boot configures when the
// application sets no spring.jackson.* property.
type Config struct {
	JDK *JDK

	// SerializationFeature
	WriteDatesAsTimestamps           bool
	WriteDurationsAsTimestamps       bool
	WriteDateTimestampsAsNanoseconds bool
	WriteDatesWithZoneID             bool
	WriteDatesWithContextTimeZone    bool
	IndentOutput                     bool
	OrderMapEntriesByKeys            bool
	FailOnEmptyBeans                 bool
	// Jackson is the Jackson line reproduced where the two differ in
	// behaviour rather than configuration: 0 (unsaid) or 2 for Jackson 2,
	// 3 for Jackson 3 (which writes a zero offset of a java.util.Date as
	// Z, refuses "+INF", and reads a negative fractional timestamp its
	// own way). rt/web takes an unsaid line to be its Boot line's for
	// the error body's timestamp.
	Jackson int
	// Jackson31 is set for Jackson 3.1 (Boot 4.1 and 4.2): it takes "+INF"
	// again, reads a negative fractional timestamp as Jackson 2 does, and
	// every floating deserializer, the primitive double's too, refuses a
	// string that does not look like a number ("1.5f", "0x1p3", " NaN ").
	Jackson31 bool
	// CombineSurrogates is JsonWriteFeature.COMBINE_UNICODE_SURROGATES_IN_UTF8:
	// a supplementary character is written as its UTF-8 bytes instead
	// of two \uXXXX escapes.
	CombineSurrogates bool
	// ByteOffsetLocations is set for Jackson 3, which locates an error
	// by byte offset where Jackson 2 gives a line and a column.
	ByteOffsetLocations bool
	// MaxNestingDepth is StreamReadConstraints.getMaxNestingDepth();
	// zero means Jackson 2's default, 1000.
	MaxNestingDepth int
	// MaxStringLength is StreamReadConstraints.getMaxStringLength(); zero
	// is Jackson 2 and 3.0's 20,000,000.
	MaxStringLength int
	// JsonGenerator.Feature
	WriteBigDecimalAsPlain bool

	// DeserializationFeature
	FailOnUnknownProperties         bool
	FailOnNullForPrimitives         bool
	FailOnNumbersForEnums           bool
	FailOnTrailingTokens            bool
	FailOnIgnoredProperties         bool
	FailOnNullCreatorProperties     bool
	FailOnMissingCreatorProperties  bool
	AcceptSingleValueAsArray        bool
	AcceptFloatAsInt                bool
	AcceptEmptyStringAsNullObject   bool
	UseBigDecimalForFloats          bool
	UseBigIntegerForInts            bool
	UseLongForInts                  bool
	AdjustDatesToContextTimeZone    bool
	ReadDateTimestampsAsNanoseconds bool
	ReadUnknownEnumValuesAsNull     bool
	// MapperFeature
	AllowCoercionOfScalars bool

	// TimeZone is the mapper's time zone id (spring.jackson.time-zone)
	// and ExplicitTimeZone whether the application set it
	// (SerializationConfig.hasExplicitTimeZone); DateFormat is a SimpleDateFormat pattern (spring.jackson.date-format)
	// or "" for Jackson's StdDateFormat.
	TimeZone         string
	ExplicitTimeZone bool
	DateFormat       string
	// DefaultContent is the content half of the default property
	// inclusion: it applies to the values of maps that no property owns.
	DefaultContent Include

	// Types are the bean and enum types of the application, so that a
	// value whose static type is Object or a supertype is written as
	// what it is.
	Types []*Type
}

// BootDefaults is the configuration of the ObjectMapper Spring Boot
// builds when no spring.jackson.* property is set.
func BootDefaults(jdk *JDK) *Config {
	return &Config{
		JDK:                              jdk,
		WriteDateTimestampsAsNanoseconds: true,
		WriteDatesWithContextTimeZone:    true,
		FailOnEmptyBeans:                 true,
		AcceptFloatAsInt:                 true,
		AdjustDatesToContextTimeZone:     true,
		ReadDateTimestampsAsNanoseconds:  true,
		AllowCoercionOfScalars:           true,
		TimeZone:                         "UTC",
	}
}

// Mapper reads and writes values the way the configured ObjectMapper
// does behind Spring's JSON message converter.
type Mapper struct {
	cfg        Config
	jdk        *JDK
	zone       *time.Location
	dateFormat *Formatter // the SimpleDateFormat for java.util.Date, nil for StdDateFormat
	byGo       map[reflect.Type]*Type
	limits     readLimits
}

// NewMapper checks the configuration and returns a Mapper. A setting
// this package does not implement is an error naming it: the
// application then cannot be served by this pack as configured.
func NewMapper(cfg *Config) (*Mapper, error) {
	if cfg.JDK == nil {
		return nil, fmt.Errorf("json: Config.JDK is required")
	}
	unsupported := []struct {
		set  bool
		name string
	}{
		{cfg.WriteDatesWithZoneID, "SerializationFeature.WRITE_DATES_WITH_ZONE_ID"},
		{!cfg.WriteDatesWithContextTimeZone, "SerializationFeature.WRITE_DATES_WITH_CONTEXT_TIME_ZONE disabled"},
		{!cfg.WriteDateTimestampsAsNanoseconds, "SerializationFeature.WRITE_DATE_TIMESTAMPS_AS_NANOSECONDS disabled"},
		{!cfg.ReadDateTimestampsAsNanoseconds, "DeserializationFeature.READ_DATE_TIMESTAMPS_AS_NANOSECONDS disabled"},
		{cfg.FailOnIgnoredProperties, "DeserializationFeature.FAIL_ON_IGNORED_PROPERTIES"},
		{cfg.FailOnNullCreatorProperties, "DeserializationFeature.FAIL_ON_NULL_CREATOR_PROPERTIES"},
		{cfg.FailOnMissingCreatorProperties, "DeserializationFeature.FAIL_ON_MISSING_CREATOR_PROPERTIES"},
		{cfg.FailOnNumbersForEnums, "DeserializationFeature.FAIL_ON_NUMBERS_FOR_ENUMS"},
		{cfg.AcceptEmptyStringAsNullObject, "DeserializationFeature.ACCEPT_EMPTY_STRING_AS_NULL_OBJECT"},
		{cfg.UseBigIntegerForInts, "DeserializationFeature.USE_BIG_INTEGER_FOR_INTS"},
		{cfg.UseLongForInts, "DeserializationFeature.USE_LONG_FOR_INTS"},
		{cfg.ReadUnknownEnumValuesAsNull, "DeserializationFeature.READ_UNKNOWN_ENUM_VALUES_AS_NULL"},
		{!cfg.AcceptFloatAsInt, "DeserializationFeature.ACCEPT_FLOAT_AS_INT disabled"},
		{!cfg.AllowCoercionOfScalars, "MapperFeature.ALLOW_COERCION_OF_SCALARS disabled"},
	}
	for _, u := range unsupported {
		if u.set {
			return nil, fmt.Errorf("json: not implemented: %s", u.name)
		}
	}
	m := &Mapper{cfg: *cfg, jdk: cfg.JDK, byGo: map[reflect.Type]*Type{}, limits: defaultLimits}
	if cfg.MaxStringLength > 0 {
		m.limits.maxString = cfg.MaxStringLength
	}
	if cfg.MaxNestingDepth > 0 {
		m.limits.maxDepth = cfg.MaxNestingDepth
	}
	zone := cfg.TimeZone
	if zone == "" {
		zone = "UTC"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, fmt.Errorf("json: time zone %q: %v", cfg.TimeZone, err)
	}
	m.zone = loc
	if cfg.DateFormat != "" {
		f, err := compilePattern(cfg.DateFormat, true)
		if err != nil {
			return nil, fmt.Errorf("json: date format %q: %v", cfg.DateFormat, err)
		}
		m.dateFormat = f
	}
	for _, t := range cfg.Types {
		if err := m.Register(t); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// Register makes a bean or enum type known for values whose static type
// is Object or a supertype.
func (m *Mapper) Register(t *Type) error {
	if t.GoType == nil {
		return fmt.Errorf("json: type %s has no GoType", t.Java)
	}
	if prev, dup := m.byGo[t.GoType]; dup && prev != t {
		return fmt.Errorf("json: Go type %v registered for both %s and %s", t.GoType, prev.Java, t.Java)
	}
	m.byGo[t.GoType] = t
	return nil
}

// Config returns the mapper's configuration.
func (m *Mapper) Config() *Config { return &m.cfg }

// WithJackson is the mapper as the given Jackson line would behave
// where the two lines differ in behaviour rather than configuration (a
// java.util.Date's zero offset as Z, the nesting limit's error text,
// byte offsets): a copy of this one with Config.Jackson set. The
// configuration's feature settings are not changed.
func (m *Mapper) WithJackson(line int) *Mapper {
	c := *m
	c.cfg.Jackson = line
	return &c
}

// IsNull reports whether v is Java's null in any of the forms values
// cross this package in.
func (m *Mapper) IsNull(v any) bool { return m.null(v) }

// null reports whether v is Java's null in any of the forms values
// cross this package in.
func (m *Mapper) null(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == m.jdk.NullString
	case bool, int8, int16, uint16, int32, int64, float32, float64:
		return false
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface, reflect.Func:
		return rv.IsNil()
	}
	return false
}
