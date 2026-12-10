// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package recorder is the Go mirror of the recorder application's data
// classes (rt/web/testdata/recorder, packages recorder.json and
// recorder.web): what the faithful translator would produce for them,
// written by hand, plus the accessors a generator would emit. The JSON
// and web packs' tests replay the recorded fixtures against it.
package recorder

import (
	"math/big"
	"reflect"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/rt/json"
	jt "github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/json/witness"
)

// ---- enums: one singleton per constant

type Color struct{ Name string }

var (
	ColorRED   = &Color{"RED"}
	ColorGREEN = &Color{"GREEN"}
	ColorBLUE  = &Color{"BLUE"}
)

type Level struct {
	Name string
	Code int32
}

var (
	LevelLOW  = &Level{"LOW", 1}
	LevelMID  = &Level{"MID", 5}
	LevelHIGH = &Level{"HIGH", 10}
)

type Status struct{ Name, Label string }

var (
	StatusOPEN       = &Status{"OPEN", "open"}
	StatusINPROGRESS = &Status{"IN_PROGRESS", "in-progress"}
	StatusDONE       = &Status{"DONE", "done"}
)

// StatusFromLabel is Status.fromLabel.
func StatusFromLabel(label string) *Status {
	for _, s := range []*Status{StatusOPEN, StatusINPROGRESS, StatusDONE} {
		if strings.EqualFold(s.Label, label) {
			return s
		}
	}
	panic(&jt.Throwable{Class: "java.lang.IllegalArgumentException", Message: "unknown status " + label})
}

type Suit struct{ Name string }

var (
	SuitHEARTS = &Suit{"HEARTS"}
	SuitSPADES = &Suit{"SPADES"}
	SuitCLUBS  = &Suit{"CLUBS"}
)

// ---- recorder.web

type Address struct {
	Street, City, Postcode string
}

type Person struct {
	Id        *int64
	Name      string
	Age       int32
	Active    *bool
	Balance   *jt.BigDecimal
	Born      *jt.LocalDate
	Favourite *Color
	Address   *Address
	Tags      *jt.Collection
}

type Line struct {
	Sku   string
	Count int32
}

type ValidatedOrder struct {
	Customer  string
	Email     string
	Code      string
	Reference string
	Quantity  int32
	Priority  *int32
	Discount  int64
	Total     *jt.BigDecimal
	Tags      *jt.Collection
	First     *Line
	Lines     *jt.Collection
	Accepted  bool
	Note      string
}

type ValidatedMisc struct {
	Negative        *int32
	NegativeOrZero  *float64
	Past            *jt.LocalDate
	PastOrPresent   *jt.LocalDateTime
	Future          *jt.Instant
	FutureOrPresent *jt.LocalDate
	MustBeFalse     *bool
	MustBeNull      string
	Attributes      *jt.Map
	Sized           *jt.Map
	Text            string
	Above           *jt.BigDecimal
	DecimalMin      *jt.BigDecimal
	LongMax         *int64
	Array           []string
}

// ---- recorder.pilot: the pilot service's DTO shapes

type ThingFieldsDto struct {
	FirstName, LastName, Address, City, Telephone string
}

type ThingDto struct {
	FirstName, LastName, Address, City, Telephone string
	Id                                            *int32
	Parts                                         *jt.Collection
}

type PartDto struct {
	Name      string
	BirthDate *jt.LocalDate
	Id        *int32
	ThingId   *int32
	Notes     *jt.Collection
}

type NoteFieldsDto struct {
	Date        *jt.LocalDate
	Description string
}

type NoteDto struct {
	Date        *jt.LocalDate
	Description string
	Id          *int32
	PartId      *int32
}

// ValidationMessageDto has a @JsonAnyGetter map.
type ValidationMessageDto struct {
	Message              string
	AdditionalProperties *jt.Map
}

// NewThingDto and NewPartDto are the no-argument constructors, which
// start the lists empty.
func NewThingDto() *ThingDto {
	t := &ThingDto{Parts: jt.List()}
	jt.InitNulls(t)
	return t
}

func NewPartDto() *PartDto {
	p := &PartDto{Notes: jt.List()}
	jt.InitNulls(p)
	return p
}

// ---- recorder.json

type Scalars struct {
	Str       string
	IntVal    int32
	LongVal   int64
	DoubleVal float64
	FloatVal  float32
	BoolVal   bool
	ShortVal  int16
	ByteVal   int8
	CharVal   uint16
	IntBox    *int32
	LongBox   *int64
	DoubleBox *float64
	FloatBox  *float32
	BoolBox   *bool
	ShortBox  *int16
	ByteBox   *int8
	CharBox   *uint16
	Decimal   *jt.BigDecimal
	BigInt    *big.Int
}

type Temporals struct {
	Date     *jt.LocalDate
	DateTime *jt.LocalDateTime
	Time     *jt.LocalTime
	Instant  *jt.Instant
	Offset   *jt.OffsetDateTime
	Zoned    *jt.ZonedDateTime
	Legacy   *jt.Date
	Duration *jt.Duration
	Uuid     *jt.UUID
}

type Containers struct {
	Strings      *jt.Collection
	Ints         *jt.Collection
	StringSet    *jt.Collection
	HashSet      *jt.Collection
	Linked       *jt.Collection
	Doubles      *jt.Collection
	Counts       *jt.Map
	Anything     *jt.Map
	HashMap      *jt.Map
	TreeMap      *jt.Map
	ByInt        *jt.Map
	ByColor      *jt.Map
	StringArray  []string
	IntArray     []int32
	Bytes        []int8
	Chars        []uint16
	Addresses    *jt.Collection
	AddressBook  *jt.Map
	Matrix       *jt.Collection
	Maybe        *jt.Optional
	Any          any
	Anys         *jt.Collection
	AddressArray []*Address
}

type Node struct {
	Name     string
	Next     *Node
	Children *jt.Collection
}

// Page is Page<T>: the type variable is erased to Object.
type Page struct {
	Content *jt.Collection
	Total   int32
	First   any
}

type Base struct {
	Id        *int64
	CreatedBy string
}

type Derived struct {
	Base
	Extra   string
	Flagged bool
}

type Formats struct {
	SlashDate      *jt.LocalDate
	SpaceDateTime  *jt.LocalDateTime
	ShortTime      *jt.LocalTime
	MillisOffset   *jt.OffsetDateTime
	LegacyDay      *jt.Date
	LegacyTokyo    *jt.Date
	NumericInstant *jt.Instant
	StringInt      int32
	StringDecimal  *jt.BigDecimal
	NumericDate    *jt.LocalDate
	UtcInstant     *jt.Instant
}

type Annotated struct {
	Alpha          string
	Zeta           string
	Original       string
	Secret         string
	Dropped        string
	ReadOnly       string
	WriteOnly      string
	Aliased        string
	NonNull        string
	NonEmptyString string
	NonEmptyList   *jt.Collection
	NonEmptyMap    *jt.Map
	NonAbsent      *jt.Optional
	NonDefaultInt  int32
	NonDefaultBool *bool
	Always         string
	NoNullValues   *jt.Map
}

type NonNullBean struct {
	A string
	B *int32
	C *jt.Collection
	D int32
}

type Money struct {
	Amount     *jt.BigDecimal
	Currency   string
	MinorUnits int32
	Memo       string
}

// NewMoney is Money(BigDecimal, String, int).
func NewMoney(amount *jt.BigDecimal, currency string, minorUnits int32) *Money {
	if currency == jt.NullString {
		currency = "XXX"
	}
	return &Money{Amount: amount, Currency: currency, MinorUnits: minorUnits, Memo: jt.NullString}
}

// Point is the record Point(int x, int y, String label, Integer z).
type Point struct {
	X, Y  int32
	Label string
	Z     *int32
}

// Init is recorder.json.Init: its default constructor runs field
// initialisers, which the Go side must run too.
type Init struct {
	Alpha, Zeta, Original string
	Count                 int32
	Boxed                 *int32
	Tags                  *jt.Collection
	Flag                  *bool
	Secret                string
	Extra                 *jt.Map
}

// NewInit is Init().
func NewInit() *Init {
	return &Init{Alpha: "a", Zeta: "z", Original: "o", Count: 7, Boxed: jt.Ptr(int32(5)), Tags: jt.List("t"), Secret: "s3cret", Extra: jt.LinkedMap()}
}

// Computed is recorder.json.Computed: constructor and setters compute
// other fields.
type Computed struct {
	Name, Slug string
	Size       int32
	Kind       string
	Log        *jt.Collection
}

// NewComputed is Computed().
func NewComputed() *Computed {
	c := &Computed{Name: jt.NullString, Kind: "computed", Slug: "new", Log: jt.List()}
	c.Log.Add("ctor")
	return c
}

// SetName is setName(String).
func (c *Computed) SetName(name string) {
	c.Name = name
	if name == jt.NullString {
		c.Slug = "none"
	} else {
		c.Slug = strings.ReplaceAll(strings.ToLower(name), " ", "-")
	}
	c.Log.Add("setName")
}

// SetSize is setSize(int).
func (c *Computed) SetSize(size int32) {
	c.Size = size * 2
	c.Log.Add("setSize")
}

// Tag is the record Tag(String name, int weight, String note) whose
// compact constructor normalises and validates.
type Tag struct {
	Name   string
	Weight int32
	Note   string
}

// NewTag is the canonical constructor with the compact constructor's code.
func NewTag(name string, weight int32, note string) *Tag {
	if name == jt.NullString {
		name = "untagged"
	}
	if weight < 0 {
		panic(&jt.Throwable{Class: "java.lang.IllegalArgumentException", Message: "weight must not be negative: " + strconv.Itoa(int(weight))})
	}
	if note == jt.NullString {
		note = name + "!"
	}
	return &Tag{Name: name, Weight: weight, Note: note}
}

// Holder is recorder.json.Holder.
type Holder struct {
	Inner    *Init
	Items    *jt.Collection
	Computed *Computed
}

// NewHolder is Holder().
func NewHolder() *Holder { return &Holder{Inner: NewInit(), Items: jt.List()} }

// Cyc is recorder.json.Cyc.
type Cyc struct {
	Name       string
	Self, Next *Cyc
}

type Enums struct {
	Color      *Color
	Level      *Level
	Status     *Status
	Suit       *Suit
	Colors     *jt.Collection
	BySuit     *jt.Map
	ByLevel    *jt.Map
	ColorArray []*Color
}

type Naming struct {
	URL         string
	Enabled     bool
	Verified    *bool
	XCoord      string
	Count       int32
	PublicField string
}

// The classes of recorder.json.Unsupported, mirrored so that rt/json
// refuses them for what they use and not for a missing accessor.
type (
	Shape  struct{ Label string }
	Circle struct {
		Shape
		Radius float64
	}
	Square struct {
		Shape
		Side float64
	}
	Unwrapping struct {
		Name    string
		Address *Address
	}
	AnyProps       struct{ Fixed string }
	CustomSer      struct{ Shout string }
	NoCreator      struct{ V string }
	Empty          struct{}
	GetterOnlyList struct{ Items *jt.Collection }
)

func enum(goType any, constants map[string]any, factory func(string) any) *witness.EnumAccessors {
	return &witness.EnumAccessors{GoType: reflect.TypeOf(goType), Constants: constants, Factory: factory}
}

// Accessors is what a generator would emit for the classes above.
func Accessors() *witness.Accessors {
	return &witness.Accessors{
		Beans: map[string]*witness.BeanAccessors{
			// Jackson 3 finds the constructor's parameter names and builds
			// an Address through it; Jackson 2 uses the setters.
			"recorder.web.Address": jt.Bean(jt.Construct[Address](nil), &witness.BeanAccessors{
				Creators: map[string]func([]any) any{
					"constructor:(java.lang.String,java.lang.String,java.lang.String)": func(a []any) any {
						return &Address{Street: jt.Str(a[0]), City: jt.Str(a[1]), Postcode: jt.Str(a[2])}
					},
				},
			}),
			"recorder.web.Person":                 jt.Bean(jt.Construct[Person](nil), nil),
			"recorder.web.ValidatedOrder$Line":    jt.Bean(jt.Construct[Line](nil), nil),
			"recorder.web.ValidatedOrder":         jt.Bean(jt.Construct(func(o *ValidatedOrder) { o.Note = "ok" }), nil),
			"recorder.web.ValidatedMisc":          jt.Bean(jt.Construct[ValidatedMisc](nil), nil),
			"recorder.pilot.ThingFieldsDto":       jt.Bean(jt.Construct[ThingFieldsDto](nil), nil),
			"recorder.pilot.ThingDto":             jt.Bean(jt.Construct(func(t *ThingDto) { t.Parts = jt.List() }), nil),
			"recorder.pilot.PartDto":              jt.Bean(jt.Construct(func(p *PartDto) { p.Notes = jt.List() }), nil),
			"recorder.pilot.NoteFieldsDto":        jt.Bean(jt.Construct[NoteFieldsDto](nil), nil),
			"recorder.pilot.NoteDto":              jt.Bean(jt.Construct[NoteDto](nil), nil),
			"recorder.pilot.ValidationMessageDto": jt.Bean(jt.Construct[ValidationMessageDto](nil), nil),
			"recorder.json.Scalars":               jt.Bean(jt.Construct[Scalars](nil), nil),
			"recorder.json.Temporals":             jt.Bean(jt.Construct[Temporals](nil), nil),
			"recorder.json.Containers":            jt.Bean(jt.Construct[Containers](nil), nil),
			"recorder.json.Node":                  jt.Bean(jt.Construct[Node](nil), nil),
			"recorder.json.Page":                  jt.Bean(jt.Construct[Page](nil), nil),
			"recorder.json.Base":                  jt.Bean(jt.Construct[Base](nil), nil),
			"recorder.json.Derived":               jt.Bean(jt.Construct[Derived](nil), nil),
			"recorder.json.Formats":               jt.Bean(jt.Construct[Formats](nil), nil),
			"recorder.json.NonNullBean":           jt.Bean(jt.Construct[NonNullBean](nil), nil),
			"recorder.json.Enums":                 jt.Bean(jt.Construct[Enums](nil), nil),
			"recorder.json.Annotated": jt.Bean(jt.Construct(func(a *Annotated) {
				a.Secret, a.Dropped, a.ReadOnly = "s3cret", "gone", "ro"
			}), &witness.BeanAccessors{
				Getters: map[string]func(any) any{
					"method:getComputed": func(o any) any { a := o.(*Annotated); return jt.Concat(a.Alpha, "/", a.Zeta) },
				},
				Setters: map[string]func(any, any){
					"method:setIngest": func(o, v any) { o.(*Annotated).Alpha = jt.Concat("ingested:", jt.Str(v)) },
				},
			}),
			"recorder.json.Money": jt.Bean(jt.Construct[Money](nil), &witness.BeanAccessors{
				Creators: map[string]func([]any) any{
					"constructor:(java.math.BigDecimal,java.lang.String,int)": func(a []any) any {
						amount, _ := a[0].(*jt.BigDecimal)
						return NewMoney(amount, jt.Str(a[1]), a[2].(int32))
					},
				},
			}),
			"recorder.json.Point": jt.Bean(jt.Construct[Point](nil), &witness.BeanAccessors{
				Creators: map[string]func([]any) any{
					"constructor:(int,int,java.lang.String,java.lang.Integer)": func(a []any) any {
						z, _ := a[3].(*int32)
						return &Point{X: a[0].(int32), Y: a[1].(int32), Label: jt.Str(a[2]), Z: z}
					},
				},
			}),
			"recorder.json.Naming": jt.Bean(jt.Construct(func(n *Naming) { n.PublicField = "pf" }), &witness.BeanAccessors{
				Getters: map[string]func(any) any{
					"method:getter":       func(any) any { return "not-a-getter" },
					"method:isNotBoolean": func(any) any { return true },
				},
			}),
			"recorder.json.Init": jt.Bean(NewInit, nil),
			"recorder.json.Computed": jt.Bean(NewComputed, &witness.BeanAccessors{
				Setters: map[string]func(any, any){
					"method:setName": func(o, v any) { o.(*Computed).SetName(jt.Str(v)) },
					"method:setSize": func(o, v any) { o.(*Computed).SetSize(v.(int32)) },
				},
			}),
			"recorder.json.Tag": jt.Bean[Tag](nil, &witness.BeanAccessors{
				Creators: map[string]func([]any) any{
					"constructor:(java.lang.String,int,java.lang.String)": func(a []any) any {
						return NewTag(jt.Str(a[0]), a[1].(int32), jt.Str(a[2]))
					},
				},
			}),
			"recorder.json.Holder":                     jt.Bean(NewHolder, nil),
			"recorder.json.Cyc":                        jt.Bean(jt.Construct[Cyc](nil), nil),
			"recorder.json.Unsupported$Shape":          jt.Bean(jt.Construct[Shape](nil), nil),
			"recorder.json.Unsupported$Circle":         jt.Bean(jt.Construct[Circle](nil), nil),
			"recorder.json.Unsupported$Square":         jt.Bean(jt.Construct[Square](nil), nil),
			"recorder.json.Unsupported$Unwrapping":     jt.Bean(jt.Construct[Unwrapping](nil), nil),
			"recorder.json.Unsupported$AnyProps":       jt.Bean(jt.Construct[AnyProps](nil), nil),
			"recorder.json.Unsupported$CustomSer":      jt.Bean(jt.Construct[CustomSer](nil), nil),
			"recorder.json.Unsupported$NoCreator":      jt.Bean(jt.Construct[NoCreator](nil), nil),
			"recorder.json.Unsupported$Empty":          jt.Bean(jt.Construct[Empty](nil), nil),
			"recorder.json.Unsupported$GetterOnlyList": jt.Bean(jt.Construct(func(g *GetterOnlyList) { g.Items = jt.List() }), nil),
		},
		Enums: map[string]*witness.EnumAccessors{
			"recorder.web.Color":  enum(ColorRED, map[string]any{"RED": ColorRED, "GREEN": ColorGREEN, "BLUE": ColorBLUE}, nil),
			"recorder.json.Level": enum(LevelLOW, map[string]any{"LOW": LevelLOW, "MID": LevelMID, "HIGH": LevelHIGH}, nil),
			"recorder.json.Status": enum(StatusOPEN, map[string]any{"OPEN": StatusOPEN, "IN_PROGRESS": StatusINPROGRESS, "DONE": StatusDONE},
				func(text string) any { return StatusFromLabel(text) }),
			"recorder.json.Suit": enum(SuitHEARTS, map[string]any{"HEARTS": SuitHEARTS, "SPADES": SuitSPADES, "CLUBS": SuitCLUBS}, nil),
		},
		Arrays: map[string]*json.ArrayOps{
			"[Lrecorder.web.Address;": json.SliceOps[*Address](),
			"[Lrecorder.web.Color;":   json.SliceOps[*Color](),
		},
	}
}
