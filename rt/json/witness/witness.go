// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package witness defines the dump the witness records from the
// application's real ObjectMapper and builds rt/json descriptors from
// it. The dump is the contract between the witness (Java, at build
// time) and the generator: a generator reads a Dump with these types
// and emits Go literals equivalent to what Build constructs, with a
// closure where Build looks an accessor up in Accessors. The pack's
// tests call Build directly, so the format is exercised against real
// Jackson recordings.
//
// The reference implementation of the Java side is
// rt/web/testdata/recorder/src/main/java/recorder/rec/Describe.java.
package witness

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"

	rt "github.com/marcelocantos/jago/rt/json"
)

// Dump is one witness recording (format 1).
type Dump struct {
	Format  int                  `json:"format"`
	Jackson string               `json:"jackson"`
	Mapper  Mapper               `json:"mapper"`
	Roots   []string             `json:"roots"`
	Types   map[string]*TypeInfo `json:"types"`
}

// Mapper is the ObjectMapper's configuration: every feature by name.
type Mapper struct {
	Serialization   map[string]bool `json:"serialization"`
	Deserialization map[string]bool `json:"deserialization"`
	MapperFeatures  map[string]bool `json:"mapperFeatures"`
	// DateTime and EnumFeatures are Jackson 3's DateTimeFeature and
	// EnumFeature; absent from a Jackson 2 dump.
	DateTime                map[string]bool `json:"dateTime"`
	EnumFeatures            map[string]bool `json:"enumFeatures"`
	Generator               map[string]bool `json:"generator"`
	Parser                  map[string]bool `json:"parser"`
	TimeZone                string          `json:"timeZone"`
	ExplicitTimeZone        bool            `json:"explicitTimeZone"`
	Locale                  string          `json:"locale"`
	DateFormat              DateFormat      `json:"dateFormat"`
	DefaultInclusion        string          `json:"defaultInclusion"`
	DefaultContentInclusion string          `json:"defaultContentInclusion"`
	NamingStrategy          *string         `json:"namingStrategy"`
	Modules                 []string        `json:"modules"`
	ReadConstraints         map[string]int  `json:"readConstraints"`
}

// DateFormat is the mapper's DateFormat: its class, and the pattern
// when it is a SimpleDateFormat.
type DateFormat struct {
	Class   string  `json:"class"`
	Pattern *string `json:"pattern"`
}

// TypeInfo is one JavaType, keyed in Dump.Types by JavaType.toCanonical().
type TypeInfo struct {
	// Java is ClassUtil.getTypeDescription: the type in backticks.
	Java string `json:"java"`
	// Raw is the raw class name (Class.getName).
	Raw string `json:"raw"`
	// Kind is enum, array, collection, map, reference, bean or scalar.
	Kind string `json:"kind"`
	// Serializer and Deserializer are the classes Jackson built for the
	// type at the root; the Error fields carry the message when it
	// could not.
	Serializer        string `json:"serializer"`
	Deserializer      string `json:"deserializer"`
	SerializerError   string `json:"serializerError"`
	DeserializerError string `json:"deserializerError"`
	// TypeInfo is set when the type carries polymorphic type information.
	TypeInfo bool `json:"typeInfo"`

	// Containers.
	Elem  string  `json:"elem"`
	Key   string  `json:"key"`
	Value string  `json:"value"`
	Impl  *string `json:"impl"`
	// Maps.
	KeySerializer   *string `json:"keySerializer"`
	KeyDeserializer *string `json:"keyDeserializer"`
	SortKeys        *bool   `json:"sortKeys"`
	// Content inclusion of a root-level map or reference serializer.
	ContentSuppressNulls *bool  `json:"contentSuppressNulls"`
	ContentSuppress      string `json:"contentSuppress"`

	// Enums.
	Constants []EnumConstant `json:"constants"`
	// LookupByName and LookupByToString are [text, constant name] pairs
	// in the order Jackson lists accepted values; the Key forms are the
	// key deserializer's.
	LookupByName        [][2]string `json:"lookupByName"`
	LookupByToString    [][2]string `json:"lookupByToString"`
	KeyLookupByName     [][2]string `json:"keyLookupByName"`
	KeyLookupByToString [][2]string `json:"keyLookupByToString"`
	// Accept and KeyAccept are the same as observed by asking the mapper
	// (see Describe.probeEnum); they take precedence when present.
	Accept          [][2]string `json:"accept"`
	KeyAccept       [][2]string `json:"keyAccept"`
	CaseInsensitive *bool       `json:"caseInsensitive"`
	// Factory is the @JsonCreator factory of a FactoryBasedEnumDeserializer
	// as Jackson prints it, and FactoryInput the type it takes.
	Factory      *string `json:"factory"`
	FactoryInput *string `json:"factoryInput"`
	DefaultValue *string `json:"defaultValue"`

	// Beans.
	Ser   *BeanSer   `json:"ser"`
	Deser *BeanDeser `json:"deser"`
}

// EnumConstant is one enum constant: its name, and the JSON text the
// mapper writes for it as a value and as a map key.
type EnumConstant struct {
	Name     string `json:"name"`
	Ordinal  int    `json:"ordinal"`
	ToString string `json:"toString"`
	JSON     string `json:"json"`
	Key      string `json:"key"`
}

// BeanSer is a BeanSerializer.
type BeanSer struct {
	Properties []SerProperty `json:"properties"`
	AnyGetter  bool          `json:"anyGetter"`
	Filter     bool          `json:"filter"`
	ObjectID   bool          `json:"objectId"`
	Shape      *string       `json:"shape"`
}

// SerProperty is one BeanPropertyWriter, in writing order.
type SerProperty struct {
	Name        string  `json:"name"`
	Unsupported string  `json:"unsupported"`
	Writer      string  `json:"writer"`
	Type        string  `json:"type"`
	Member      *Member `json:"member"`
	// SuppressNulls is willSuppressNulls(); Suppress is none, empty
	// (MARKER_FOR_EMPTY) or value, with the value's JSON in SuppressValue.
	SuppressNulls        bool    `json:"suppressNulls"`
	Suppress             string  `json:"suppress"`
	SuppressValue        *string `json:"suppressValue"`
	Serializer           *string `json:"serializer"`
	ContentSuppressNulls *bool   `json:"contentSuppressNulls"`
	ContentSuppress      string  `json:"contentSuppress"`
	SortKeys             *bool   `json:"sortKeys"`
	Format               *Format `json:"format"`
	Unwrapped            bool    `json:"unwrapped"`
	// Views says a @JsonView is declared. It has no effect unless the
	// handler method selects a view, which is for the generator to refuse.
	Views    bool `json:"views"`
	TypeInfo bool `json:"typeInfo"`
	// Inclusion and ContentInclusion are the property's
	// findPropertyInclusion, defaults merged in.
	Inclusion        *string `json:"inclusion"`
	ContentInclusion *string `json:"contentInclusion"`
}

// BeanDeser is a BeanDeserializer.
type BeanDeser struct {
	Creator          Creator         `json:"creator"`
	Properties       []DeserProperty `json:"properties"`
	IgnoreAllUnknown bool            `json:"ignoreAllUnknown"`
	Ignored          []string        `json:"ignored"`
	Included         []string        `json:"included"`
	AnySetter        bool            `json:"anySetter"`
	Unwrapped        bool            `json:"unwrapped"`
	ExternalTypeID   bool            `json:"externalTypeId"`
	ObjectID         bool            `json:"objectId"`
	Injectables      bool            `json:"injectables"`
	Views            bool            `json:"views"`
	CaseInsensitive  bool            `json:"caseInsensitive"`
}

// Creator is the ValueInstantiator: how an instance is made.
type Creator struct {
	// Kind is default, properties, delegating or none.
	Kind        string          `json:"kind"`
	Member      *Member         `json:"member"`
	Params      []DeserProperty `json:"params"`
	FromString  bool            `json:"fromString"`
	FromInt     bool            `json:"fromInt"`
	FromLong    bool            `json:"fromLong"`
	FromDouble  bool            `json:"fromDouble"`
	FromBoolean bool            `json:"fromBoolean"`
}

// DeserProperty is one SettableBeanProperty.
type DeserProperty struct {
	Name             string   `json:"name"`
	Property         string   `json:"property"`
	Type             string   `json:"type"`
	Member           *Member  `json:"member"`
	CreatorIndex     int      `json:"creatorIndex"`
	Required         bool     `json:"required"`
	Aliases          []string `json:"aliases"`
	Deserializer     *string  `json:"deserializer"`
	TypeInfo         bool     `json:"typeInfo"`
	Format           *Format  `json:"format"`
	Nulls            *string  `json:"nulls"`
	ContentNulls     *string  `json:"contentNulls"`
	Views            bool     `json:"views"`
	ManagedReference *string  `json:"managedReference"`
	Injectable       bool     `json:"injectable"`
}

// Member is the accessor Jackson uses: a method, field, constructor or
// constructor parameter.
type Member struct {
	Kind   string   `json:"kind"`
	Class  string   `json:"class"`
	Name   string   `json:"name"`
	Params []string `json:"params"`
	Index  int      `json:"index"`
	Owner  *Member  `json:"owner"`
	Static bool     `json:"static"`
}

// Key is how Accessors names the member: "method:getName",
// "field:name", "constructor:(java.lang.String,int)".
func (m *Member) Key() string {
	switch m.Kind {
	case "constructor":
		return "constructor:(" + strings.Join(m.Params, ",") + ")"
	case "method":
		if m.Static {
			return "static:" + m.Name + "(" + strings.Join(m.Params, ",") + ")"
		}
		return "method:" + m.Name
	}
	return m.Kind + ":" + m.Name
}

// Format is the JsonFormat.Value in effect at a property.
type Format struct {
	Shape    string          `json:"shape"`
	Pattern  *string         `json:"pattern"`
	TimeZone *string         `json:"timezone"`
	Locale   *string         `json:"locale"`
	Lenient  *bool           `json:"lenient"`
	Features map[string]bool `json:"features"`
}

// Load reads a dump file.
func Load(path string) (*Dump, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	d := &Dump{}
	if err := json.Unmarshal(data, d); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if strings.HasPrefix(d.Jackson, "3.") {
		// Jackson 3 renamed its packages and some classes; the rest of
		// this package knows them by their Jackson 2 names.
		d = &Dump{}
		if err := json.Unmarshal(jackson3Class.ReplaceAllFunc(data, jackson2Name), d); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	if d.Format != 1 {
		return nil, fmt.Errorf("%s: witness dump format %d is not supported (want 1)", path, d.Format)
	}
	return d, nil
}

// Accessors is the Go side of the application's classes: what a
// generator emits as closures over the translated structs.
type Accessors struct {
	// Beans and Enums are keyed by binary class name.
	Beans map[string]*BeanAccessors
	Enums map[string]*EnumAccessors
	// Arrays are the object array types, keyed by raw class name
	// ("[Lrecorder.web.Address;"). Arrays of primitives, boxes and
	// Strings need no entry.
	Arrays map[string]*rt.ArrayOps
}

// BeanAccessors are one class's accessors, keyed by Member.Key.
type BeanAccessors struct {
	GoType   reflect.Type
	New      func() any
	Creators map[string]func(args []any) any
	Getters  map[string]func(bean any) any
	Setters  map[string]func(bean any, v any)
}

// EnumAccessors are one enum's constants by name and, when it has a
// @JsonCreator factory taking a String, that factory.
type EnumAccessors struct {
	GoType    reflect.Type
	Constants map[string]any
	Factory   func(text string) any
}

// Built is the outcome of Build.
type Built struct {
	Config *rt.Config
	// Types are the descriptors by canonical type name.
	Types map[string]*rt.Type
}

// Type returns the descriptor of a canonical type name; it panics when
// the dump does not describe it.
func (b *Built) Type(name string) *rt.Type {
	t := b.Types[name]
	if t == nil {
		panic("witness: the dump does not describe " + name)
	}
	return t
}

// Unsupported is why a type cannot be read or written by rt/json. The
// operation that needs the type stays on Java.
type Unsupported struct {
	Type   string
	Reason string
}

func (u *Unsupported) Error() string {
	return "json: not implemented for " + u.Type + ": " + u.Reason
}

// Build turns a dump and the accessors into a mapper configuration and
// type descriptors. A mapper setting rt/json does not implement is an
// error; a type it does not implement is built with Unreadable or
// Unwritable set, so that only the operations that need it are affected.
func Build(d *Dump, jdk *rt.JDK, acc *Accessors) (*Built, error) {
	cfg, err := config(&d.Mapper, jdk)
	if err != nil {
		return nil, err
	}
	b := &builder{d: d, jdk: jdk, acc: acc, cfg: cfg, types: map[string]*rt.Type{}}
	keys := make([]string, 0, len(d.Types))
	for k := range d.Types {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.types[k] = &rt.Type{}
	}
	for _, k := range keys {
		b.build(k)
	}
	b.propagate(keys)
	// A value whose static type is Object is written as its class
	// erased, so only the unparameterised description of a class is
	// registered for that.
	for _, k := range keys {
		if t := b.types[k]; t.GoType != nil && k == d.Types[k].Raw && (t.Kind == rt.KindBean || t.Kind == rt.KindEnum) {
			cfg.Types = append(cfg.Types, t)
		}
	}
	return &Built{Config: cfg, Types: b.types}, nil
}

// features the generator and runtime need no knowledge of: they only
// influence what the witness resolved, which the dump already carries.
var introspectionOnly = map[string]bool{
	"ALLOW_EXPLICIT_PROPERTY_RENAMING": true, "ALLOW_FINAL_FIELDS_AS_MUTATORS": true, "ALLOW_IS_GETTERS_FOR_NON_BOOLEAN": true,
	"ALLOW_VOID_VALUED_PROPERTIES": true, "APPLY_DEFAULT_VALUES": true, "AUTO_DETECT_CREATORS": true, "AUTO_DETECT_FIELDS": true,
	"AUTO_DETECT_GETTERS": true, "AUTO_DETECT_IS_GETTERS": true, "AUTO_DETECT_SETTERS": true, "CAN_OVERRIDE_ACCESS_MODIFIERS": true,
	"DEFAULT_VIEW_INCLUSION": true, "FIX_FIELD_NAME_UPPER_CASE_PREFIX": true, "IGNORE_DUPLICATE_MODULE_REGISTRATIONS": true,
	"IGNORE_MERGE_FOR_UNMERGEABLE": true, "INFER_BUILDER_TYPE_BINDINGS": true, "INFER_CREATOR_FROM_CONSTRUCTOR_PROPERTIES": true,
	"INFER_PROPERTY_MUTATORS": true, "INVERSE_READ_WRITE_ACCESS": true, "OVERRIDE_PUBLIC_ACCESS_MODIFIERS": true,
	"PROPAGATE_TRANSIENT_MARKER": true, "REQUIRE_HANDLERS_FOR_JAVA8_OPTIONALS": true, "REQUIRE_HANDLERS_FOR_JAVA8_TIMES": true,
	"REQUIRE_SETTERS_FOR_GETTERS": true, "REQUIRE_TYPE_ID_FOR_SUBTYPES": true, "SORT_CREATOR_PROPERTIES_BY_DECLARATION_ORDER": true,
	"SORT_CREATOR_PROPERTIES_FIRST": true, "SORT_PROPERTIES_ALPHABETICALLY": true, "USE_ANNOTATIONS": true, "USE_GETTERS_AS_SETTERS": true,
	"USE_STD_BEAN_NAMING": true, "USE_WRAPPER_NAME_AS_PROPERTY_NAME": true, "ACCEPT_CASE_INSENSITIVE_PROPERTIES": true,
	"ACCEPT_CASE_INSENSITIVE_ENUMS": true, "BLOCK_UNSAFE_POLYMORPHIC_BASE_TYPES": true, "USE_BASE_TYPE_AS_DEFAULT_IMPL": true,
	// Baked into the enum constants and lookups the dump records.
	"WRITE_ENUMS_USING_TO_STRING": true, "WRITE_ENUMS_USING_INDEX": true, "WRITE_ENUM_KEYS_USING_INDEX": true,
	"READ_ENUMS_USING_TO_STRING": true,
	// No observable effect on a response body or on what is accepted.
	"CLOSE_CLOSEABLE": true, "EAGER_SERIALIZER_FETCH": true, "EAGER_DESERIALIZER_FETCH": true, "FLUSH_AFTER_WRITE_VALUE": true,
	"AUTO_CLOSE_SOURCE": true, "AUTO_CLOSE_TARGET": true, "AUTO_CLOSE_JSON_CONTENT": true, "FLUSH_PASSED_TO_STREAM": true,
	"USE_FAST_DOUBLE_PARSER": true, "USE_FAST_BIG_NUMBER_PARSER": true, "USE_FAST_DOUBLE_WRITER": true, "CLEAR_CURRENT_TOKEN_ON_CLOSE": true,
}

// jackson3Class finds a Jackson 3 class name in a dump's JSON text.
var jackson3Class = regexp.MustCompile(`"tools\.jackson\.[A-Za-z0-9_.$]+"`)

// renamed3 are the Jackson 3 classes whose Jackson 2 counterpart is
// not found by the package rules of jackson2Name.
var renamed3 = map[string]string{
	"tools.jackson.databind.ser.UnrolledBeanSerializer":                jacksonSer + "BeanSerializer",
	"tools.jackson.databind.ser.bean.UnwrappingBeanPropertyWriter":     jacksonSer + "impl.UnwrappingBeanPropertyWriter",
	"tools.jackson.databind.ser.jdk.StringArraySerializer":             jacksonSer + "impl.StringArraySerializer",
	"tools.jackson.databind.ser.jdk.StringCollectionSerializer":        jacksonSer + "impl.StringCollectionSerializer",
	"tools.jackson.databind.ser.jdk.JavaUtilDateSerializer":            jacksonSer + "std.DateSerializer",
	"tools.jackson.databind.deser.jdk.JavaUtilDateDeserializer":        jacksonDeser + "std.DateDeserializers$DateDeserializer",
	"tools.jackson.databind.ser.jackson.JsonValueSerializer":           jacksonSer + "std.JsonValueSerializer",
	"tools.jackson.databind.ext.jdk8.Jdk8OptionalSerializer":           "com.fasterxml.jackson.datatype.jdk8.OptionalSerializer",
	"tools.jackson.databind.ext.jdk8.Jdk8OptionalDeserializer":         "com.fasterxml.jackson.datatype.jdk8.OptionalDeserializer",
	"tools.jackson.databind.deser.bean.BeanDeserializer":               jacksonDeser + "BeanDeserializer",
	"tools.jackson.databind.deser.bean.BeanDeserializerBase":           jacksonDeser + "BeanDeserializerBase",
	"tools.jackson.databind.deser.jackson.JsonNodeDeserializer":        jacksonDeser + "std.JsonNodeDeserializer",
	"tools.jackson.databind.deser.jackson.JacksonDeserializers":        jacksonDeser + "std.JacksonDeserializers",
	"tools.jackson.databind.ser.jackson.JacksonSerializableSerializer": jacksonSer + "std.SerializableSerializer",
}

// jackson2Name turns a quoted Jackson 3 class name into the Jackson 2
// name of the same class. A class without a counterpart keeps a name
// nothing here recognises, so the type that needs it is refused.
func jackson2Name(quoted []byte) []byte {
	name := string(quoted[1 : len(quoted)-1])
	if to, ok := renamed3[name]; ok {
		return []byte(`"` + to + `"`)
	}
	for _, rule := range [][2]string{
		{"tools.jackson.databind.ext.javatime.", "com.fasterxml.jackson.datatype.jsr310."},
		{"tools.jackson.databind.ser.jdk.", jacksonSer + "std."},
		{"tools.jackson.databind.deser.jdk.", jacksonDeser + "std."},
		{"tools.jackson.", "com.fasterxml.jackson."},
	} {
		if rest, ok := strings.CutPrefix(name, rule[0]); ok {
			name = rule[1] + rest
			break
		}
	}
	for _, r := range [][2]string{
		{".JDKKeyDeserializer", ".StdKeyDeserializer"}, {".JDKKeySerializers", ".StdKeySerializers"},
		{".JDKArraySerializers", ".StdArraySerializers"},
	} {
		name = strings.Replace(name, r[0], r[1], 1)
	}
	return []byte(`"` + name + `"`)
}

type featureGroup struct {
	name     string
	got      map[string]bool
	defaults map[string]bool
	set      map[string]*bool
}

func config(m *Mapper, jdk *rt.JDK) (*rt.Config, error) {
	cfg := rt.BootDefaults(jdk)
	type group = featureGroup
	groups := []group{
		{"SerializationFeature", m.Serialization, bootSerialization, map[string]*bool{
			"WRITE_DATES_AS_TIMESTAMPS":            &cfg.WriteDatesAsTimestamps,
			"WRITE_DURATIONS_AS_TIMESTAMPS":        &cfg.WriteDurationsAsTimestamps,
			"WRITE_DATE_TIMESTAMPS_AS_NANOSECONDS": &cfg.WriteDateTimestampsAsNanoseconds,
			"WRITE_DATES_WITH_ZONE_ID":             &cfg.WriteDatesWithZoneID,
			"WRITE_DATES_WITH_CONTEXT_TIME_ZONE":   &cfg.WriteDatesWithContextTimeZone,
			"INDENT_OUTPUT":                        &cfg.IndentOutput,
			"ORDER_MAP_ENTRIES_BY_KEYS":            &cfg.OrderMapEntriesByKeys,
			"FAIL_ON_EMPTY_BEANS":                  &cfg.FailOnEmptyBeans,
		}},
		{"DeserializationFeature", m.Deserialization, bootDeserialization, map[string]*bool{
			"FAIL_ON_UNKNOWN_PROPERTIES":          &cfg.FailOnUnknownProperties,
			"FAIL_ON_NULL_FOR_PRIMITIVES":         &cfg.FailOnNullForPrimitives,
			"FAIL_ON_NUMBERS_FOR_ENUMS":           &cfg.FailOnNumbersForEnums,
			"FAIL_ON_TRAILING_TOKENS":             &cfg.FailOnTrailingTokens,
			"FAIL_ON_IGNORED_PROPERTIES":          &cfg.FailOnIgnoredProperties,
			"FAIL_ON_NULL_CREATOR_PROPERTIES":     &cfg.FailOnNullCreatorProperties,
			"FAIL_ON_MISSING_CREATOR_PROPERTIES":  &cfg.FailOnMissingCreatorProperties,
			"ACCEPT_SINGLE_VALUE_AS_ARRAY":        &cfg.AcceptSingleValueAsArray,
			"ACCEPT_FLOAT_AS_INT":                 &cfg.AcceptFloatAsInt,
			"ACCEPT_EMPTY_STRING_AS_NULL_OBJECT":  &cfg.AcceptEmptyStringAsNullObject,
			"USE_BIG_DECIMAL_FOR_FLOATS":          &cfg.UseBigDecimalForFloats,
			"USE_BIG_INTEGER_FOR_INTS":            &cfg.UseBigIntegerForInts,
			"USE_LONG_FOR_INTS":                   &cfg.UseLongForInts,
			"ADJUST_DATES_TO_CONTEXT_TIME_ZONE":   &cfg.AdjustDatesToContextTimeZone,
			"READ_DATE_TIMESTAMPS_AS_NANOSECONDS": &cfg.ReadDateTimestampsAsNanoseconds,
			"READ_UNKNOWN_ENUM_VALUES_AS_NULL":    &cfg.ReadUnknownEnumValuesAsNull,
		}},
		{"MapperFeature", m.MapperFeatures, bootMapperFeatures, map[string]*bool{
			"ALLOW_COERCION_OF_SCALARS": &cfg.AllowCoercionOfScalars,
		}},
		{"JsonGenerator.Feature", m.Generator, bootGenerator, map[string]*bool{
			"WRITE_BIGDECIMAL_AS_PLAIN": &cfg.WriteBigDecimalAsPlain,
		}},
		{"JsonParser.Feature", m.Parser, bootParser, map[string]*bool{}},
	}
	maxString := 20000000
	if m.DateTime != nil {
		groups = config3(m, cfg)
		cfg.ByteOffsetLocations = true
		cfg.Jackson = 3
		if is31(m) {
			// Jackson 3.1: its nine new features hold their defaults or are
			// refused by name, and its string limit is 100,000,000.
			maxString = boot31MaxStringLength
			cfg.Jackson31 = true
			cfg.MaxStringLength = maxString
		}
	}
	for _, g := range groups {
		names := make([]string, 0, len(g.got))
		for n := range g.got {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			v := g.got[n]
			if p := g.set[n]; p != nil {
				*p = v
				continue
			}
			if introspectionOnly[n] {
				continue
			}
			def, known := g.defaults[n]
			if !known {
				return nil, fmt.Errorf("json: not implemented: %s.%s (a feature this pack has no record of)", g.name, n)
			}
			if v != def {
				return nil, fmt.Errorf("json: not implemented: %s.%s = %v", g.name, n, v)
			}
		}
	}
	if m.DateTime == nil {
		// Recorded for Jackson 3 only, whose messages differ.
		if cfg.FailOnTrailingTokens {
			return nil, fmt.Errorf("json: not implemented: DeserializationFeature.FAIL_ON_TRAILING_TOKENS on Jackson 2")
		}
		if !cfg.FailOnEmptyBeans {
			return nil, fmt.Errorf("json: not implemented: SerializationFeature.FAIL_ON_EMPTY_BEANS disabled on Jackson 2")
		}
	}
	cfg.TimeZone = m.TimeZone
	cfg.ExplicitTimeZone = m.ExplicitTimeZone
	switch m.DateFormat.Class {
	case "com.fasterxml.jackson.databind.util.StdDateFormat":
	case "java.text.SimpleDateFormat":
		if m.DateFormat.Pattern == nil {
			return nil, fmt.Errorf("json: the witness recorded a SimpleDateFormat without its pattern")
		}
		cfg.DateFormat = *m.DateFormat.Pattern
	default:
		return nil, fmt.Errorf("json: not implemented: date format class %s", m.DateFormat.Class)
	}
	inc, err := include(m.DefaultContentInclusion)
	if err != nil {
		return nil, err
	}
	cfg.DefaultContent = inc
	want := map[string]int{"maxNestingDepth": 1000, "maxNumberLength": 1000, "maxStringLength": maxString, "maxNameLength": 50000, "maxDocumentLength": -1}
	if depth, ok := m.ReadConstraints["maxNestingDepth"]; ok {
		// Jackson 2 allows 1000 levels by default, Jackson 3 half that.
		cfg.MaxNestingDepth = depth
		want["maxNestingDepth"] = depth
	}
	for k, v := range m.ReadConstraints {
		if w, ok := want[k]; !ok || w != v {
			return nil, fmt.Errorf("json: not implemented: StreamReadConstraints.%s = %d", k, v)
		}
	}
	return cfg, nil
}

// is31 says the dump is of Jackson 3.1: only it has the features that 3.1
// added.
func is31(m *Mapper) bool {
	_, ok := m.Serialization["APPLY_JSON_INCLUDE_FOR_CONTAINERS"]
	return ok
}

// config3 is the feature layout of a Jackson 3 dump: the same
// settings, under the enums Jackson 3 moved them to.
func config3(m *Mapper, cfg *rt.Config) []featureGroup {
	ser, deser, mapper, dt := boot4Serialization, boot4Deserialization, boot4MapperFeatures, boot4DateTime
	if is31(m) {
		ser, deser, mapper, dt = boot31Serialization, boot31Deserialization, boot31MapperFeatures, boot31DateTime
	}
	return []featureGroup{
		{"SerializationFeature", m.Serialization, ser, map[string]*bool{
			"INDENT_OUTPUT":             &cfg.IndentOutput,
			"ORDER_MAP_ENTRIES_BY_KEYS": &cfg.OrderMapEntriesByKeys,
			"FAIL_ON_EMPTY_BEANS":       &cfg.FailOnEmptyBeans,
		}},
		{"DeserializationFeature", m.Deserialization, deser, map[string]*bool{
			"FAIL_ON_UNKNOWN_PROPERTIES":         &cfg.FailOnUnknownProperties,
			"FAIL_ON_NULL_FOR_PRIMITIVES":        &cfg.FailOnNullForPrimitives,
			"FAIL_ON_TRAILING_TOKENS":            &cfg.FailOnTrailingTokens,
			"FAIL_ON_IGNORED_PROPERTIES":         &cfg.FailOnIgnoredProperties,
			"FAIL_ON_NULL_CREATOR_PROPERTIES":    &cfg.FailOnNullCreatorProperties,
			"FAIL_ON_MISSING_CREATOR_PROPERTIES": &cfg.FailOnMissingCreatorProperties,
			"ACCEPT_SINGLE_VALUE_AS_ARRAY":       &cfg.AcceptSingleValueAsArray,
			"ACCEPT_FLOAT_AS_INT":                &cfg.AcceptFloatAsInt,
			"ACCEPT_EMPTY_STRING_AS_NULL_OBJECT": &cfg.AcceptEmptyStringAsNullObject,
			"USE_BIG_DECIMAL_FOR_FLOATS":         &cfg.UseBigDecimalForFloats,
			"USE_BIG_INTEGER_FOR_INTS":           &cfg.UseBigIntegerForInts,
			"USE_LONG_FOR_INTS":                  &cfg.UseLongForInts,
		}},
		{"MapperFeature", m.MapperFeatures, mapper, map[string]*bool{
			"ALLOW_COERCION_OF_SCALARS": &cfg.AllowCoercionOfScalars,
		}},
		{"DateTimeFeature", m.DateTime, dt, map[string]*bool{
			"WRITE_DATES_AS_TIMESTAMPS":            &cfg.WriteDatesAsTimestamps,
			"WRITE_DURATIONS_AS_TIMESTAMPS":        &cfg.WriteDurationsAsTimestamps,
			"WRITE_DATE_TIMESTAMPS_AS_NANOSECONDS": &cfg.WriteDateTimestampsAsNanoseconds,
			"WRITE_DATES_WITH_ZONE_ID":             &cfg.WriteDatesWithZoneID,
			"WRITE_DATES_WITH_CONTEXT_TIME_ZONE":   &cfg.WriteDatesWithContextTimeZone,
			"ADJUST_DATES_TO_CONTEXT_TIME_ZONE":    &cfg.AdjustDatesToContextTimeZone,
			"READ_DATE_TIMESTAMPS_AS_NANOSECONDS":  &cfg.ReadDateTimestampsAsNanoseconds,
		}},
		{"EnumFeature", m.EnumFeatures, boot4Enum, map[string]*bool{
			"FAIL_ON_NUMBERS_FOR_ENUMS":        &cfg.FailOnNumbersForEnums,
			"READ_UNKNOWN_ENUM_VALUES_AS_NULL": &cfg.ReadUnknownEnumValuesAsNull,
		}},
		{"StreamWriteFeature", m.Generator, boot4Generator, map[string]*bool{
			"WRITE_BIGDECIMAL_AS_PLAIN":          &cfg.WriteBigDecimalAsPlain,
			"COMBINE_UNICODE_SURROGATES_IN_UTF8": &cfg.CombineSurrogates,
		}},
		{"StreamReadFeature", m.Parser, boot4Parser, map[string]*bool{}},
	}
}

// bound reports whether the JDK binding supplies a value type.
func (b *builder) bound(kind rt.Kind) bool {
	j := b.jdk
	switch kind {
	case rt.KindBigInteger:
		return j.BigInteger.Make != nil
	case rt.KindBigDecimal:
		return j.BigDecimal.Make != nil
	case rt.KindLocalDate:
		return j.LocalDate.Make != nil
	case rt.KindLocalTime:
		return j.LocalTime.Make != nil
	case rt.KindLocalDateTime:
		return j.LocalDateTime.Make != nil
	case rt.KindInstant:
		return j.Instant.Make != nil
	case rt.KindOffsetDateTime:
		return j.OffsetDateTime.Make != nil
	case rt.KindZonedDateTime:
		return j.ZonedDateTime.Make != nil
	case rt.KindDate:
		return j.Date.Make != nil
	case rt.KindDuration:
		return j.Duration.Make != nil
	case rt.KindUUID:
		return j.UUID.Make != nil
	}
	return true
}

func include(name string) (rt.Include, error) {
	switch name {
	case "ALWAYS", "USE_DEFAULTS", "":
		return rt.Always, nil
	case "NON_NULL":
		return rt.NonNull, nil
	case "NON_ABSENT":
		return rt.NonAbsent, nil
	case "NON_EMPTY":
		return rt.NonEmpty, nil
	case "NON_DEFAULT":
		return rt.NonDefault, nil
	}
	return 0, fmt.Errorf("json: not implemented: inclusion %s", name)
}

type builder struct {
	d     *Dump
	jdk   *rt.JDK
	acc   *Accessors
	cfg   *rt.Config
	types map[string]*rt.Type
}

const (
	jacksonSer   = "com.fasterxml.jackson.databind.ser."
	jacksonDeser = "com.fasterxml.jackson.databind.deser."
	jsr310Ser    = "com.fasterxml.jackson.datatype.jsr310.ser."
	jsr310Deser  = "com.fasterxml.jackson.datatype.jsr310.deser."
)

// scalar describes a raw class Jackson handles with a dedicated
// serializer and deserializer: the kind, and the classes that mean the
// standard behaviour (the first is the root one; the rest are the
// contextual variants a property may have).
type scalar struct {
	kind  rt.Kind
	boxed bool
	ser   []string
	deser []string
}

var scalars = map[string]scalar{
	"java.lang.String":    {rt.KindString, false, []string{jacksonSer + "std.StringSerializer"}, []string{jacksonDeser + "std.StringDeserializer"}},
	"boolean":             {rt.KindBool, false, []string{jacksonSer + "std.BooleanSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$BooleanDeserializer"}},
	"java.lang.Boolean":   {rt.KindBool, true, []string{jacksonSer + "std.BooleanSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$BooleanDeserializer"}},
	"int":                 {rt.KindInt, false, []string{jacksonSer + "std.NumberSerializers$IntegerSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$IntegerDeserializer"}},
	"java.lang.Integer":   {rt.KindInt, true, []string{jacksonSer + "std.NumberSerializers$IntegerSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$IntegerDeserializer"}},
	"long":                {rt.KindLong, false, []string{jacksonSer + "std.NumberSerializers$LongSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$LongDeserializer"}},
	"java.lang.Long":      {rt.KindLong, true, []string{jacksonSer + "std.NumberSerializers$LongSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$LongDeserializer"}},
	"short":               {rt.KindShort, false, []string{jacksonSer + "std.NumberSerializers$ShortSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$ShortDeserializer"}},
	"java.lang.Short":     {rt.KindShort, true, []string{jacksonSer + "std.NumberSerializers$ShortSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$ShortDeserializer"}},
	"byte":                {rt.KindByte, false, []string{jacksonSer + "std.NumberSerializers$IntLikeSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$ByteDeserializer"}},
	"java.lang.Byte":      {rt.KindByte, true, []string{jacksonSer + "std.NumberSerializers$IntLikeSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$ByteDeserializer"}},
	"char":                {rt.KindChar, false, []string{jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$CharacterDeserializer"}},
	"java.lang.Character": {rt.KindChar, true, []string{jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$CharacterDeserializer"}},
	"float":               {rt.KindFloat, false, []string{jacksonSer + "std.NumberSerializers$FloatSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$FloatDeserializer"}},
	"java.lang.Float":     {rt.KindFloat, true, []string{jacksonSer + "std.NumberSerializers$FloatSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$FloatDeserializer"}},
	"double":              {rt.KindDouble, false, []string{jacksonSer + "std.NumberSerializers$DoubleSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$DoubleDeserializer"}},
	"java.lang.Double":    {rt.KindDouble, true, []string{jacksonSer + "std.NumberSerializers$DoubleSerializer", jacksonSer + "std.ToStringSerializer"}, []string{jacksonDeser + "std.NumberDeserializers$DoubleDeserializer"}},
	"java.math.BigInteger": {rt.KindBigInteger, true, []string{jacksonSer + "std.NumberSerializer", jacksonSer + "std.ToStringSerializer"},
		[]string{jacksonDeser + "std.NumberDeserializers$BigIntegerDeserializer"}},
	"java.math.BigDecimal": {rt.KindBigDecimal, true, []string{jacksonSer + "std.NumberSerializer", jacksonSer + "std.ToStringSerializer", jacksonSer + "std.NumberSerializer$BigDecimalAsStringSerializer"},
		[]string{jacksonDeser + "std.NumberDeserializers$BigDecimalDeserializer"}},
	"java.lang.Object": {rt.KindObject, true, []string{jacksonSer + "impl.UnknownSerializer"},
		[]string{jacksonDeser + "std.UntypedObjectDeserializerNR", jacksonDeser + "std.UntypedObjectDeserializer", jacksonDeser + "std.UntypedObjectDeserializer$Vanilla"}},
	"java.time.LocalDate":      {rt.KindLocalDate, true, []string{jsr310Ser + "LocalDateSerializer"}, []string{jsr310Deser + "LocalDateDeserializer"}},
	"java.time.LocalTime":      {rt.KindLocalTime, true, []string{jsr310Ser + "LocalTimeSerializer"}, []string{jsr310Deser + "LocalTimeDeserializer"}},
	"java.time.LocalDateTime":  {rt.KindLocalDateTime, true, []string{jsr310Ser + "LocalDateTimeSerializer"}, []string{jsr310Deser + "LocalDateTimeDeserializer"}},
	"java.time.Instant":        {rt.KindInstant, true, []string{jsr310Ser + "InstantSerializer"}, []string{jsr310Deser + "InstantDeserializer"}},
	"java.time.OffsetDateTime": {rt.KindOffsetDateTime, true, []string{jsr310Ser + "OffsetDateTimeSerializer"}, []string{jsr310Deser + "InstantDeserializer"}},
	"java.time.ZonedDateTime":  {rt.KindZonedDateTime, true, []string{jsr310Ser + "ZonedDateTimeSerializer"}, []string{jsr310Deser + "InstantDeserializer"}},
	"java.time.Duration":       {rt.KindDuration, true, []string{jsr310Ser + "DurationSerializer"}, []string{jsr310Deser + "DurationDeserializer"}},
	"java.util.Date":           {rt.KindDate, true, []string{jacksonSer + "std.DateSerializer"}, []string{jacksonDeser + "std.DateDeserializers$DateDeserializer"}},
	"java.util.UUID":           {rt.KindUUID, true, []string{jacksonSer + "std.UUIDSerializer"}, []string{jacksonDeser + "std.UUIDDeserializer"}},
}

func oneOf(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func strip(java string) string { return strings.Trim(java, "`") }

func unsupported(typ, format string, args ...any) error {
	return &Unsupported{Type: typ, Reason: fmt.Sprintf(format, args...)}
}

func (b *builder) build(key string) {
	info := b.d.Types[key]
	t := b.types[key]
	t.Java = strip(info.Java)
	t.Class = className(info.Raw)
	t.Declared = t.Class
	both := func(err error) {
		if t.Unreadable == nil {
			t.Unreadable = err
		}
		if t.Unwritable == nil {
			t.Unwritable = err
		}
	}
	if info.TypeInfo {
		both(unsupported(key, "polymorphic type information (@JsonTypeInfo)"))
	}
	if info.SerializerError != "" {
		t.Unwritable = unsupported(key, "Jackson builds no serializer: %s", firstLine(info.SerializerError))
	}
	if info.DeserializerError != "" {
		t.Unreadable = unsupported(key, "Jackson builds no deserializer: %s", firstLine(info.DeserializerError))
	}
	checkSer := func(allowed ...string) {
		if info.Serializer != "" && !oneOf(allowed, info.Serializer) && t.Unwritable == nil {
			t.Unwritable = unsupported(key, "serializer %s", info.Serializer)
		}
	}
	checkDeser := func(allowed ...string) {
		if info.Deserializer != "" && !oneOf(allowed, info.Deserializer) && t.Unreadable == nil {
			t.Unreadable = unsupported(key, "deserializer %s", info.Deserializer)
		}
	}
	switch info.Kind {
	case "scalar":
		s, ok := scalars[info.Raw]
		if !ok {
			t.Kind = rt.KindObject
			both(unsupported(key, "type %s", info.Raw))
			return
		}
		t.Kind, t.Boxed = s.kind, s.boxed
		checkSer(s.ser...)
		checkDeser(s.deser...)
		if !b.bound(s.kind) {
			both(unsupported(key, "the Java runtime binding has no %s", info.Raw))
		}
	case "enum":
		b.enum(key, info, t)
		checkSer(jacksonSer+"std.EnumSerializer", jacksonSer+"std.JsonValueSerializer")
		checkDeser(jacksonDeser+"std.EnumDeserializer", jacksonDeser+"std.FactoryBasedEnumDeserializer")
	case "array":
		t.Elem = b.types[info.Elem]
		switch info.Raw {
		case "[B":
			t.Kind = rt.KindByteArray
			checkSer(jacksonSer + "std.ByteArraySerializer")
			checkDeser(jacksonDeser + "std.PrimitiveArrayDeserializers$ByteDeser")
		case "[C":
			t.Kind = rt.KindCharArray
			checkSer(jacksonSer + "std.StdArraySerializers$CharArraySerializer")
			checkDeser(jacksonDeser + "std.PrimitiveArrayDeserializers$CharDeser")
		default:
			t.Kind = rt.KindArray
			t.Array = b.arrayOps(info.Raw)
			if t.Array == nil {
				both(unsupported(key, "no accessors for array type %s", info.Raw))
			}
			if !strings.HasPrefix(info.Serializer, jacksonSer+"std.") && !strings.HasPrefix(info.Serializer, jacksonSer+"impl.") {
				checkSer()
			}
			if !strings.HasPrefix(info.Deserializer, jacksonDeser+"std.") {
				checkDeser()
			}
		}
	case "collection":
		t.Kind = rt.KindCollection
		t.Elem = b.types[info.Elem]
		checkSer(jacksonSer+"std.CollectionSerializer", jacksonSer+"impl.StringCollectionSerializer",
			jacksonSer+"impl.IndexedListSerializer", jacksonSer+"impl.IndexedStringListSerializer")
		checkDeser(jacksonDeser+"std.CollectionDeserializer", jacksonDeser+"std.StringCollectionDeserializer")
		t.StringElements = info.Deserializer == jacksonDeser+"std.StringCollectionDeserializer"
		if info.Impl == nil {
			if t.Unreadable == nil {
				t.Unreadable = unsupported(key, "the witness recorded no implementation class")
			}
		} else {
			t.Class = *info.Impl
			t.Java = *info.Impl + typeArgs(t.Java)
			if b.jdk.NewCollection(*info.Impl) == nil && t.Unreadable == nil {
				t.Unreadable = unsupported(key, "collection class %s", *info.Impl)
			}
		}
	case "map":
		t.Kind = rt.KindMap
		t.Key = b.types[info.Key]
		t.Elem = b.types[info.Value]
		checkSer(jacksonSer + "std.MapSerializer")
		checkDeser(jacksonDeser + "std.MapDeserializer")
		if info.SortKeys != nil {
			t.SortKeys = *info.SortKeys
		}
		if info.Impl == nil {
			if t.Unreadable == nil {
				t.Unreadable = unsupported(key, "the witness recorded no implementation class")
			}
		} else {
			t.Class = *info.Impl
			t.Java = *info.Impl + typeArgs(t.Java)
			if b.jdk.NewMap(*info.Impl) == nil && t.Unreadable == nil {
				t.Unreadable = unsupported(key, "map class %s", *info.Impl)
			}
		}
		keyInfo := b.d.Types[info.Key]
		switch keyKind(keyInfo) {
		case "string", "int", "enum":
		case "write-only":
			if t.Unreadable == nil {
				t.Unreadable = unsupported(key, "reading map keys of type %s", info.Key)
			}
		default:
			both(unsupported(key, "map keys of type %s", info.Key))
		}
	case "reference":
		t.Kind = rt.KindOptional
		t.Elem = b.types[info.Elem]
		if info.Raw != "java.util.Optional" {
			both(unsupported(key, "reference type %s", info.Raw))
		}
		checkSer("com.fasterxml.jackson.datatype.jdk8.OptionalSerializer")
		checkDeser("com.fasterxml.jackson.datatype.jdk8.OptionalDeserializer")
	case "bean":
		t.Kind = rt.KindBean
		b.bean(key, info, t)
	default:
		t.Kind = rt.KindObject
		both(unsupported(key, "witness kind %q", info.Kind))
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// className turns Class.getName of an array into the form Jackson
// prints ("[Lp.X;" is "p.X[]").
func className(raw string) string {
	dims := 0
	for strings.HasPrefix(raw, "[") {
		raw = raw[1:]
		dims++
	}
	if dims == 0 {
		return raw
	}
	prim := map[string]string{"Z": "boolean", "B": "byte", "C": "char", "S": "short", "I": "int", "J": "long", "F": "float", "D": "double"}
	if p, ok := prim[raw]; ok {
		raw = p
	} else {
		raw = strings.TrimSuffix(strings.TrimPrefix(raw, "L"), ";")
	}
	return raw + strings.Repeat("[]", dims)
}

func typeArgs(java string) string {
	if i := strings.IndexByte(java, '<'); i >= 0 {
		return java[i:]
	}
	return ""
}

func keyKind(info *TypeInfo) string {
	if info == nil {
		return ""
	}
	if info.Kind == "enum" {
		return "enum"
	}
	switch info.Raw {
	case "java.lang.String", "java.lang.Object":
		return "string"
	case "java.lang.Integer", "java.lang.Long", "java.lang.Short", "java.lang.Byte":
		return "int"
	case "java.time.LocalDate":
		return "string"
	case "java.lang.Boolean", "java.util.UUID", "java.math.BigInteger":
		return "write-only"
	}
	return ""
}

func (b *builder) arrayOps(raw string) *rt.ArrayOps {
	switch raw {
	case "[Z":
		return rt.SliceOps[bool]()
	case "[S":
		return rt.SliceOps[int16]()
	case "[I":
		return rt.SliceOps[int32]()
	case "[J":
		return rt.SliceOps[int64]()
	case "[F":
		return rt.SliceOps[float32]()
	case "[D":
		return rt.SliceOps[float64]()
	case "[Ljava.lang.Boolean;":
		return rt.SliceOps[*bool]()
	case "[Ljava.lang.Integer;":
		return rt.SliceOps[*int32]()
	case "[Ljava.lang.Long;":
		return rt.SliceOps[*int64]()
	case "[Ljava.lang.Double;":
		return rt.SliceOps[*float64]()
	case "[Ljava.lang.String;":
		null := b.jdk.NullString
		return &rt.ArrayOps{
			Len: func(arr any) int { return len(arr.([]string)) },
			At:  func(arr any, i int) any { return arr.([]string)[i] },
			Make: func(elems []any) any {
				out := make([]string, len(elems))
				for i, e := range elems {
					if e == nil {
						out[i] = null
					} else {
						out[i] = e.(string)
					}
				}
				return out
			},
		}
	}
	if b.acc != nil {
		return b.acc.Arrays[raw]
	}
	return nil
}

func (b *builder) enum(key string, info *TypeInfo, t *rt.Type) {
	t.Kind = rt.KindEnum
	e := &rt.Enum{Class: info.Raw}
	t.Enum = e
	var acc *EnumAccessors
	if b.acc != nil {
		acc = b.acc.Enums[info.Raw]
	}
	if acc == nil {
		err := unsupported(key, "no accessors for enum %s", info.Raw)
		t.Unreadable, t.Unwritable = err, err
		return
	}
	t.GoType = acc.GoType
	byName := map[string]*rt.EnumConstant{}
	for _, c := range info.Constants {
		v, ok := acc.Constants[c.Name]
		if !ok {
			err := unsupported(key, "no Go constant for %s.%s", info.Raw, c.Name)
			t.Unreadable, t.Unwritable = err, err
			return
		}
		ec := &rt.EnumConstant{Value: v, Name: c.Name, JSON: c.JSON, Key: c.Key}
		e.Constants = append(e.Constants, ec)
		byName[c.Name] = ec
	}
	names := func(pairs [][2]string) []rt.EnumName {
		var out []rt.EnumName
		for _, p := range pairs {
			if c := byName[p[1]]; c != nil {
				out = append(out, rt.EnumName{Text: p[0], Constant: c})
			}
		}
		return out
	}
	toString := b.d.Mapper.Deserialization["READ_ENUMS_USING_TO_STRING"]
	byToString := func() []rt.EnumName {
		var out []rt.EnumName
		for _, c := range info.Constants {
			out = append(out, rt.EnumName{Text: c.ToString, Constant: byName[c.Name]})
		}
		return out
	}
	switch {
	case info.Accept != nil:
		e.Accept = names(info.Accept)
	case toString && info.LookupByToString != nil:
		e.Accept = names(info.LookupByToString)
	case toString:
		e.Accept = byToString()
	default:
		e.Accept = names(info.LookupByName)
	}
	switch {
	case info.KeyAccept != nil:
		e.KeyAccept = names(info.KeyAccept)
	case toString && info.KeyLookupByToString != nil:
		e.KeyAccept = names(info.KeyLookupByToString)
	case toString:
		e.KeyAccept = byToString()
	default:
		e.KeyAccept = names(info.KeyLookupByName)
	}
	if info.CaseInsensitive != nil {
		e.CaseInsensitive = *info.CaseInsensitive
	}
	if info.DefaultValue != nil && b.d.Mapper.Deserialization["READ_UNKNOWN_ENUM_VALUES_USING_DEFAULT_VALUE"] {
		t.Unreadable = unsupported(key, "READ_UNKNOWN_ENUM_VALUES_USING_DEFAULT_VALUE with @JsonEnumDefaultValue")
	}
	if info.Deserializer == jacksonDeser+"std.FactoryBasedEnumDeserializer" {
		if acc.Factory == nil {
			t.Unreadable = unsupported(key, "no accessor for the @JsonCreator factory of %s", info.Raw)
		}
		e.Factory = acc.Factory
		if info.Factory != nil {
			e.FactoryDesc = *info.Factory
		}
		// Jackson records no input type when the factory takes a String
		// (it then hands it the token's text).
		if info.FactoryInput != nil || !strings.HasSuffix(e.FactoryDesc, "(java.lang.String)]") {
			t.Unreadable = unsupported(key, "a @JsonCreator factory that does not take a String")
		}
	}
}

func (b *builder) format(key, where string, f *Format, t *rt.Type) (*rt.Format, error) {
	if f == nil {
		return nil, nil
	}
	out := &rt.Format{}
	switch f.Shape {
	case "ANY", "NATURAL", "SCALAR":
	case "STRING":
		out.Shape = rt.ShapeString
	case "NUMBER":
		out.Shape = rt.ShapeNumber
	case "NUMBER_INT":
		out.Shape = rt.ShapeNumberInt
	case "NUMBER_FLOAT":
		out.Shape = rt.ShapeNumberFloat
	case "ARRAY":
		out.Shape = rt.ShapeArray
	default:
		return nil, unsupported(key, "%s: @JsonFormat(shape = %s)", where, f.Shape)
	}
	if f.Pattern != nil {
		out.Pattern = *f.Pattern
	}
	if f.TimeZone != nil {
		out.TimeZone = *f.TimeZone
	}
	if f.Locale != nil {
		out.Locale = *f.Locale
	}
	if len(f.Features) > 0 || f.Lenient != nil {
		return nil, unsupported(key, "%s: @JsonFormat with features or leniency", where)
	}
	if out.Shape == rt.ShapeAny && out.Pattern == "" && out.TimeZone == "" {
		return nil, nil
	}
	// A format only means something to the types that consult it.
	switch t.Kind {
	case rt.KindLocalDate, rt.KindLocalTime, rt.KindLocalDateTime, rt.KindInstant, rt.KindOffsetDateTime, rt.KindZonedDateTime, rt.KindDate:
		if out.Pattern != "" {
			if _, err := rt.CompileAnyPattern(out.Pattern, t.Kind == rt.KindDate); err != nil {
				return nil, unsupported(key, "%s: %v", where, err)
			}
		}
		if out.Locale != "" && !strings.HasPrefix(out.Locale, "en") {
			return nil, unsupported(key, "%s: @JsonFormat(locale = %s)", where, out.Locale)
		}
	case rt.KindDuration:
		if out.Pattern != "" {
			return nil, unsupported(key, "%s: @JsonFormat(pattern) on a Duration", where)
		}
	case rt.KindByte, rt.KindShort, rt.KindInt, rt.KindLong, rt.KindFloat, rt.KindDouble, rt.KindBigInteger, rt.KindBigDecimal:
		if out.Shape != rt.ShapeString || out.Pattern != "" {
			if out.Shape == rt.ShapeNumber || out.Shape == rt.ShapeNumberInt || out.Shape == rt.ShapeNumberFloat {
				return nil, nil
			}
			return nil, unsupported(key, "%s: @JsonFormat on a number other than shape = STRING", where)
		}
	default:
		return nil, unsupported(key, "%s: @JsonFormat on %s", where, t.Java)
	}
	return out, nil
}

func (b *builder) bean(key string, info *TypeInfo, t *rt.Type) {
	bean := &rt.Bean{Class: info.Raw}
	t.Bean = bean
	var acc *BeanAccessors
	if b.acc != nil {
		acc = b.acc.Beans[info.Raw]
	}
	if acc == nil {
		err := unsupported(key, "no accessors for class %s", info.Raw)
		t.Unreadable, t.Unwritable = err, err
		return
	}
	t.GoType = acc.GoType
	if err := b.beanSer(key, info, bean, acc); err != nil && t.Unwritable == nil {
		t.Unwritable = err
	}
	if err := b.beanDeser(key, info, bean, acc); err != nil && t.Unreadable == nil {
		t.Unreadable = err
	}
}

func (b *builder) content(nulls *bool, suppress string) rt.Include {
	if nulls == nil {
		return b.cfg.DefaultContent
	}
	switch suppress {
	case "empty":
		return rt.NonEmpty
	case "value":
		return rt.NonDefault
	}
	if *nulls {
		return rt.NonNull
	}
	return rt.Always
}

func (b *builder) beanSer(key string, info *TypeInfo, bean *rt.Bean, acc *BeanAccessors) error {
	if info.Serializer != jacksonSer+"BeanSerializer" {
		if info.Serializer == "" {
			return unsupported(key, "Jackson builds no serializer: %s", firstLine(info.SerializerError))
		}
		return unsupported(key, "serializer %s", info.Serializer)
	}
	s := info.Ser
	if s == nil {
		return unsupported(key, "the witness recorded no serializer properties")
	}
	switch {
	case s.AnyGetter:
		return unsupported(key, "@JsonAnyGetter")
	case s.Filter:
		return unsupported(key, "@JsonFilter")
	case s.ObjectID:
		return unsupported(key, "@JsonIdentityInfo")
	case s.Shape != nil && *s.Shape != "ANY" && *s.Shape != "NATURAL" && *s.Shape != "OBJECT":
		return unsupported(key, "@JsonFormat(shape = %s) on the class", *s.Shape)
	}
	for i := range s.Properties {
		p := &s.Properties[i]
		where := "property " + p.Name
		switch {
		case p.Unsupported != "":
			return unsupported(key, "%s: %s", where, p.Unsupported)
		case p.Writer != jacksonSer+"BeanPropertyWriter" && p.Writer != jacksonSer+"AnyGetterWriter":
			return unsupported(key, "%s: property writer %s", where, p.Writer)
		case p.Unwrapped:
			return unsupported(key, "%s: @JsonUnwrapped", where)
		case p.TypeInfo:
			return unsupported(key, "%s: polymorphic type information", where)
		case p.Member == nil:
			return unsupported(key, "%s: no member recorded", where)
		}
		pt := b.types[p.Type]
		if pt == nil {
			return unsupported(key, "%s: type %s is not in the dump", where, p.Type)
		}
		if p.Serializer != nil {
			if err := b.propertySerializer(key, where, p.Type, *p.Serializer); err != nil {
				return err
			}
		}
		get := acc.Getters[p.Member.Key()]
		if get == nil {
			return unsupported(key, "%s: no accessor %s", where, p.Member.Key())
		}
		prop := &rt.Property{Name: p.Name, Type: pt, Get: get}
		if p.Writer == jacksonSer+"AnyGetterWriter" {
			// Jackson 2.19 and later list the any-getter among the
			// properties, where its entries are written. Types are
			// built in name order, so this bean can be visited before
			// its map type and the built kind is still unset; the
			// dump's kind is that same fact.
			kind := pt.Kind
			if kind == rt.KindInvalid {
				if info := b.d.Types[p.Type]; info != nil && info.Kind == "map" {
					kind = rt.KindMap
				}
			}
			if kind != rt.KindMap {
				return unsupported(key, "%s: @JsonAnyGetter on a %s", where, p.Type)
			}
			prop.AnyGetter = true
		}
		switch {
		case !p.SuppressNulls:
			prop.Include = rt.Always
		case p.Suppress == "empty":
			prop.Include = rt.NonEmpty
		case p.Suppress == "value":
			prop.Include = rt.NonDefault
			if p.SuppressValue == nil {
				return unsupported(key, "%s: NON_DEFAULT with a default value that has no JSON form", where)
			}
			prop.Default = *p.SuppressValue
		default:
			prop.Include = rt.NonNull
		}
		prop.Content = b.content(p.ContentSuppressNulls, p.ContentSuppress)
		if p.ContentSuppressNulls == nil && p.ContentInclusion != nil && *p.ContentInclusion != "USE_DEFAULTS" {
			// The property's serializer is found at run time (a
			// non-final declared type), so Jackson applies the content
			// inclusion then; it is the property's own.
			inc, err := include(*p.ContentInclusion)
			if err != nil {
				return unsupported(key, "%s: %v", where, err)
			}
			prop.Content = inc
		}
		f, err := b.format(key, where, p.Format, b.d.typeAfterBuild(pt, p.Type))
		if err != nil {
			return err
		}
		prop.Format = f
		if p.SortKeys != nil && *p.SortKeys != pt.SortKeys {
			return unsupported(key, "%s: map key ordering that differs from the type's", where)
		}
		bean.Props = append(bean.Props, prop)
	}
	return nil
}

// typeAfterBuild returns t with its kind decided, building it on
// demand: format checks need the kind of a property's type, which may
// not have been visited yet.
func (d *Dump) typeAfterBuild(t *rt.Type, key string) *rt.Type {
	if t.Kind != rt.KindInvalid {
		return t
	}
	info := d.Types[key]
	probe := &rt.Type{Java: strip(info.Java)}
	if s, ok := scalars[info.Raw]; ok && info.Kind == "scalar" {
		probe.Kind = s.kind
	} else {
		probe.Kind = rt.KindObject
	}
	return probe
}

// propertySerializer checks that a property's contextual serializer is
// the standard one for its type.
func (b *builder) propertySerializer(key, where, typeKey, class string) error {
	info := b.d.Types[typeKey]
	if info == nil {
		return nil
	}
	if info.Kind == "scalar" {
		if s, ok := scalars[info.Raw]; ok {
			if !oneOf(s.ser, class) {
				return unsupported(key, "%s: serializer %s", where, class)
			}
		}
		return nil
	}
	for _, prefix := range []string{jacksonSer, jsr310Ser, "com.fasterxml.jackson.datatype.jdk8."} {
		if strings.HasPrefix(class, prefix) {
			return nil
		}
	}
	return unsupported(key, "%s: serializer %s", where, class)
}

func (b *builder) beanDeser(key string, info *TypeInfo, bean *rt.Bean, acc *BeanAccessors) error {
	if info.Deserializer != jacksonDeser+"BeanDeserializer" {
		if info.Deserializer == "" {
			return unsupported(key, "Jackson builds no deserializer: %s", firstLine(info.DeserializerError))
		}
		return unsupported(key, "deserializer %s", info.Deserializer)
	}
	d := info.Deser
	if d == nil {
		return unsupported(key, "the witness recorded no deserializer properties")
	}
	switch {
	case d.AnySetter:
		return unsupported(key, "@JsonAnySetter")
	case d.Unwrapped:
		return unsupported(key, "@JsonUnwrapped")
	case d.ExternalTypeID:
		return unsupported(key, "external type ids")
	case d.ObjectID:
		return unsupported(key, "@JsonIdentityInfo")
	case d.Injectables:
		return unsupported(key, "@JacksonInject")
	case len(d.Included) > 0:
		return unsupported(key, "@JsonIncludeProperties")
	case d.Creator.FromString || d.Creator.FromInt || d.Creator.FromLong || d.Creator.FromDouble || d.Creator.FromBoolean:
		return unsupported(key, "a creator that takes a scalar")
	}
	property := func(p *DeserProperty) (*rt.Setter, error) {
		where := "property " + p.Name
		switch p.Property {
		case jacksonDeser + "impl.MethodProperty", jacksonDeser + "impl.FieldProperty", jacksonDeser + "CreatorProperty":
		default:
			return nil, unsupported(key, "%s: %s", where, p.Property)
		}
		switch {
		case p.TypeInfo:
			return nil, unsupported(key, "%s: polymorphic type information", where)
		case p.Injectable:
			return nil, unsupported(key, "%s: @JacksonInject", where)
		case p.ManagedReference != nil:
			return nil, unsupported(key, "%s: @JsonManagedReference", where)
		case p.Nulls != nil && *p.Nulls != "DEFAULT":
			return nil, unsupported(key, "%s: @JsonSetter(nulls = %s)", where, *p.Nulls)
		case p.ContentNulls != nil && *p.ContentNulls != "DEFAULT":
			return nil, unsupported(key, "%s: @JsonSetter(contentNulls = %s)", where, *p.ContentNulls)
		}
		pt := b.types[p.Type]
		if pt == nil {
			return nil, unsupported(key, "%s: type %s is not in the dump", where, p.Type)
		}
		s := &rt.Setter{Name: p.Name, Aliases: p.Aliases, Type: pt, CreatorIndex: p.CreatorIndex, Required: p.Required}
		f, err := b.format(key, where, p.Format, b.d.typeAfterBuild(pt, p.Type))
		if err != nil {
			return nil, err
		}
		s.Format = f
		if p.Property != jacksonDeser+"CreatorProperty" {
			if p.Member == nil {
				return nil, unsupported(key, "%s: no member recorded", where)
			}
			s.Set = acc.Setters[p.Member.Key()]
			if s.Set == nil {
				return nil, unsupported(key, "%s: no accessor %s", where, p.Member.Key())
			}
		}
		return s, nil
	}
	switch d.Creator.Kind {
	case "default":
		if acc.New == nil {
			return unsupported(key, "no accessor for the default constructor")
		}
		bean.New = acc.New
	case "properties":
		if d.Creator.Member == nil {
			return unsupported(key, "no creator member recorded")
		}
		bean.Creator = acc.Creators[d.Creator.Member.Key()]
		if bean.Creator == nil {
			return unsupported(key, "no accessor for creator %s", d.Creator.Member.Key())
		}
		for i := range d.Creator.Params {
			s, err := property(&d.Creator.Params[i])
			if err != nil {
				return err
			}
			bean.Params = append(bean.Params, s)
		}
	default:
		return unsupported(key, "creator kind %q", d.Creator.Kind)
	}
	for i := range d.Properties {
		p := &d.Properties[i]
		if p.CreatorIndex >= 0 && p.CreatorIndex < len(bean.Params) && bean.Params[p.CreatorIndex].Name == p.Name {
			bean.Setters = append(bean.Setters, bean.Params[p.CreatorIndex])
			continue
		}
		s, err := property(p)
		if err != nil {
			return err
		}
		bean.Setters = append(bean.Setters, s)
	}
	bean.IgnoreUnknown = d.IgnoreAllUnknown
	bean.Ignored = d.Ignored
	bean.CaseInsensitive = d.CaseInsensitive
	return nil
}

// propagate marks a type unreadable or unwritable when a type it
// contains is, to a fixed point.
func (b *builder) propagate(keys []string) {
	for changed := true; changed; {
		changed = false
		for _, k := range keys {
			t := b.types[k]
			var parts []*rt.Type
			var labels []string
			add := func(p *rt.Type, label string) {
				if p != nil {
					parts = append(parts, p)
					labels = append(labels, label)
				}
			}
			add(t.Elem, "its element type")
			add(t.Key, "its key type")
			if t.Unwritable == nil {
				for i, p := range parts {
					if p.Unwritable != nil {
						t.Unwritable = unsupported(k, "%s: %v", labels[i], p.Unwritable)
						changed = true
						break
					}
				}
			}
			if t.Unreadable == nil {
				for i, p := range parts {
					if p.Unreadable != nil {
						t.Unreadable = unsupported(k, "%s: %v", labels[i], p.Unreadable)
						changed = true
						break
					}
				}
			}
			if t.Bean == nil {
				continue
			}
			if t.Unwritable == nil {
				for _, p := range t.Bean.Props {
					if p.Type.Unwritable != nil {
						t.Unwritable = unsupported(k, "property %s: %v", p.Name, p.Type.Unwritable)
						changed = true
						break
					}
				}
			}
			if t.Unreadable == nil {
				for _, s := range t.Bean.Setters {
					if s.Type.Unreadable != nil {
						t.Unreadable = unsupported(k, "property %s: %v", s.Name, s.Type.Unreadable)
						changed = true
						break
					}
				}
			}
		}
	}
}
