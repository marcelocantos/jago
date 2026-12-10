// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import (
	"math/big"
	"reflect"
)

// Kind says how values of a Type are written and read.
type Kind uint8

const (
	KindInvalid Kind = iota
	KindString
	KindBool
	KindByte
	KindShort
	KindChar
	KindInt
	KindLong
	KindFloat
	KindDouble
	KindBigInteger
	KindBigDecimal
	KindEnum
	KindBean
	KindCollection // java.util.Collection and its subtypes
	KindArray      // a Java array of anything but byte or char
	KindByteArray  // byte[]: base64 text
	KindCharArray  // char[]: a string
	KindMap
	KindOptional
	KindObject // java.lang.Object: decided by the value at run time
	KindLocalDate
	KindLocalTime
	KindLocalDateTime
	KindInstant
	KindOffsetDateTime
	KindZonedDateTime
	KindDate // java.util.Date
	KindDuration
	KindUUID
)

// Type describes one Java type as the application's ObjectMapper
// resolved it. Types form a graph (a bean's properties point at
// types, which may point back), so they are built first and linked
// afterwards; see package witness for the builder the tests use and
// the README for the literal form a generator emits.
//
// Values cross this package as Go values in the encoding's form
// (docs/design/encoding.md): a String is a Go string (null is
// java.NullString or a nil interface), a primitive is its Go type, a
// boxed primitive is a pointer (*int32) or nil, a class instance is its
// pointer, and the JDK types are whatever JDK below converts.
type Type struct {
	Kind Kind
	// Boxed marks java.lang.Integer and friends: null is a value. A
	// primitive reads null as zero and is written from the plain Go type.
	Boxed bool
	// Java is the type as Jackson describes it in messages, without the
	// backticks: "int", "java.lang.Integer",
	// "java.util.ArrayList<java.lang.String>". For a collection or map
	// it names the concrete class Jackson instantiates.
	Java string
	// Class is the raw class in the same position: "java.util.ArrayList".
	// Declared is the raw class as declared ("java.util.List"), which
	// differs from Class only for collections and maps.
	Class    string
	Declared string
	// Elem is the element type of a collection, array or Optional and
	// the value type of a map; Key is a map's key type.
	Elem, Key *Type
	Bean      *Bean
	Enum      *Enum
	// Array converts a Java array type to and from elements.
	Array *ArrayOps
	// StringElements marks the collection types Jackson reads with
	// StringCollectionDeserializer (their error paths differ).
	StringElements bool
	// SortKeys writes a map's entries in key order
	// (SerializationFeature.ORDER_MAP_ENTRIES_BY_KEYS, or a SortedMap).
	SortKeys bool
	// Format is the @JsonFormat in effect for a root value of this type.
	Format *Format
	// GoType is the Go type of a bean pointer or enum constant, for
	// values whose static type is Object or a supertype.
	GoType reflect.Type
	// Unreadable and Unwritable, when set, say why this pack cannot read
	// or write the type; the operation that needs it must stay on Java.
	Unreadable, Unwritable error
}

// Include is a resolved JsonInclude.Include.
type Include uint8

const (
	Always Include = iota
	NonNull
	NonAbsent
	NonEmpty
	NonDefault
)

// Shape is JsonFormat.Shape as far as it is supported.
type Shape uint8

const (
	ShapeAny Shape = iota
	ShapeString
	ShapeNumber
	ShapeNumberInt
	ShapeNumberFloat
	ShapeArray
)

// Format is the @JsonFormat in effect at a property or type.
type Format struct {
	Shape    Shape
	Pattern  string // a DateTimeFormatter (java.time) or SimpleDateFormat (java.util.Date) pattern
	TimeZone string // a zone id; "" when not given
	Locale   string
}

// Bean is a class Jackson handles with BeanSerializer and
// BeanDeserializer.
type Bean struct {
	// Class is the binary class name: recorder.web.Person.
	Class string

	// Props are the properties written, in Jackson's order.
	Props []*Property

	// New is the default creator; nil when the class is built through
	// Creator.
	New func() any
	// Creator builds an instance from Params (a property-based creator:
	// an annotated constructor or factory, or a record's canonical
	// constructor). Arguments arrive in parameter order.
	Creator func(args []any) any
	Params  []*Setter
	// Setters are the properties that can be read, creator parameters
	// included, in Jackson's order.
	Setters []*Setter
	// IgnoreUnknown is @JsonIgnoreProperties(ignoreUnknown = true);
	// Ignored are the names it lists (and properties that are write-only).
	IgnoreUnknown bool
	Ignored       []string
	// CaseInsensitive is MapperFeature.ACCEPT_CASE_INSENSITIVE_PROPERTIES.
	CaseInsensitive bool

	lookup map[string]*Setter
}

// Property is one property Jackson writes.
type Property struct {
	Name string
	Type *Type
	// Get returns the property of bean.
	Get func(bean any) any
	// Include is the inclusion rule resolved for the property; the
	// value Default, as JSON text, is what NonDefault suppresses for a
	// scalar ("0", "false", "\"\"").
	Include Include
	Default string
	// Content is the rule for the values of a map or the content of an
	// Optional at this property.
	Content Include
	Format  *Format
	// AnyGetter marks a @JsonAnyGetter: Type is the map's, and its
	// entries are written in the property's place.
	AnyGetter bool
}

// Setter is one property Jackson reads.
type Setter struct {
	Name    string
	Aliases []string
	Type    *Type
	// Set stores v into bean; nil for a creator parameter with no
	// setter or field.
	Set func(bean any, v any)
	// CreatorIndex is the position in Bean.Params, or -1.
	CreatorIndex int
	// Required is @JsonProperty(required = true) on a creator parameter.
	Required bool
	Format   *Format
}

// Enum is an enum class.
type Enum struct {
	Class string
	// Constants are in declaration (ordinal) order.
	Constants []*EnumConstant
	// Accept maps input text to a constant, in the order Jackson lists
	// the accepted values in its error message.
	Accept []EnumName
	// KeyAccept is the same for the class used as a map key.
	KeyAccept []EnumName
	// Factory is a @JsonCreator static factory taking a String: Jackson
	// hands it the text (or the text of a number) and wraps what it
	// throws. It replaces Accept.
	Factory func(text string) any
	// FactoryDesc is how Jackson prints that factory in a message:
	// "[method recorder.json.Status#fromLabel(java.lang.String)]".
	FactoryDesc string
	// CaseInsensitive is MapperFeature.ACCEPT_CASE_INSENSITIVE_ENUMS.
	CaseInsensitive bool

	byValue map[any]*EnumConstant
}

// EnumConstant is one constant of an Enum.
type EnumConstant struct {
	// Value is the Go singleton.
	Value any
	Name  string
	// JSON is the text Jackson writes for the constant, quotes
	// included: "\"RED\"" or "5" for a numeric @JsonValue.
	JSON string
	// Key is the constant as a map key (without quotes).
	Key string
}

// EnumName is one accepted spelling of a constant.
type EnumName struct {
	Text     string
	Constant *EnumConstant
}

// ArrayOps converts between a Java array (a typed Go slice) and its
// elements.
type ArrayOps struct {
	// Len and At read a slice.
	Len func(arr any) int
	At  func(arr any, i int) any
	// Make builds a slice from elements.
	Make func(elems []any) any
}

// SliceOps is the ArrayOps of []T whose elements cross as T.
func SliceOps[T any]() *ArrayOps {
	return &ArrayOps{
		Len: func(arr any) int { return len(arr.([]T)) },
		At:  func(arr any, i int) any { return arr.([]T)[i] },
		Make: func(elems []any) any {
			out := make([]T, len(elems))
			for i, e := range elems {
				if e != nil {
					out[i] = e.(T)
				}
			}
			return out
		},
	}
}

// The JDK value types, as the data Jackson reads and writes of them.
type (
	// DateParts is a java.time.LocalDate.
	DateParts struct {
		Year       int
		Month, Day int
	}
	// TimeParts is a java.time.LocalTime.
	TimeParts struct {
		Hour, Minute, Second, Nano int
	}
	// DateTimeParts is a java.time.LocalDateTime.
	DateTimeParts struct {
		DateParts
		TimeParts
	}
	// InstantParts is a java.time.Instant: seconds since the epoch and
	// a nanosecond adjustment in [0, 1e9).
	InstantParts struct {
		Seconds int64
		Nanos   int
	}
	// OffsetParts is a java.time.OffsetDateTime; with Zone set it is a
	// java.time.ZonedDateTime.
	OffsetParts struct {
		DateTimeParts
		Offset int // seconds east of UTC
		Zone   string
	}
	// DurationParts is a java.time.Duration: seconds and a nanosecond
	// adjustment in [0, 1e9).
	DurationParts struct {
		Seconds int64
		Nanos   int
	}
)

// Adapter converts one JDK type between its Go representation and the
// data above.
type Adapter[P any] struct {
	// Parts reads a non-null value.
	Parts func(v any) P
	// Make builds a value.
	Make func(p P) any
}

// JDK binds the JDK types to their Go representation. Generated code
// passes the binding rt/java provides; the pack's tests use the
// stand-in in package jsontest.
type JDK struct {
	// NullString is java.NullString, the Go value of a null String.
	NullString string

	BigInteger     Adapter[*big.Int]
	BigDecimal     Adapter[Decimal]
	LocalDate      Adapter[DateParts]
	LocalTime      Adapter[TimeParts]
	LocalDateTime  Adapter[DateTimeParts]
	Instant        Adapter[InstantParts]
	OffsetDateTime Adapter[OffsetParts]
	ZonedDateTime  Adapter[OffsetParts]
	Date           Adapter[int64] // java.util.Date: milliseconds since the epoch
	Duration       Adapter[DurationParts]
	UUID           Adapter[[16]byte]

	// NewCollection instantiates a collection class by name
	// ("java.util.ArrayList", "java.util.HashSet", ...); nil when the
	// class is not available.
	NewCollection func(class string) any
	// Add appends to a collection; Elements lists one in iteration order.
	Add      func(coll any, elem any)
	Elements func(coll any) []any

	// NewMap instantiates a map class by name; Put stores an entry;
	// Entries visits a map in iteration order.
	NewMap  func(class string) any
	Put     func(m any, key, value any)
	Entries func(m any, visit func(key, value any))

	// NewOptional builds an Optional; Optional reads one.
	NewOptional func(value any, present bool) any
	Optional    func(o any) (value any, present bool)

	// Classify says what a value whose static type is Object is. It
	// returns nil for a value it does not know, which is then looked up
	// among the bean and enum types registered with the Mapper.
	Classify func(v any) *Type

	// Thrown describes a value recovered from a panic in application
	// code (a creator, a factory, a setter): the Java throwable's
	// message and class. ok is false when the value is not a Java
	// throwable, in which case the panic continues.
	Thrown func(recovered any) (message string, hasMessage bool, class string, ok bool)
}
