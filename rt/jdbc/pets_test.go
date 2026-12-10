// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"sort"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
)

// The Go twins of the recorder's Pets.java: the pilot service's entity
// classes, shaped the way the translator shapes a class (a struct that
// embeds its superclass, a self pointer, Java's null as nil or
// java.NullString), with the bean descriptors a generator registers
// for a class used with BeanPropertyRowMapper or
// BeanPropertySqlParameterSource.

func petsClass(simple string) *java.Class {
	return java.NewClass("jago.recorder.Pets$"+simple, simple, java.KindClass)
}

var (
	ownerClass     = petsClass("Owner")
	petTypeClass   = petsClass("PetType")
	petClass       = petsClass("Pet")
	visitClass     = petsClass("Visit")
	jdbcPetClass   = petsClass("JdbcPet")
	gadgetClass    = petsClass("Gadget")
	noDefaultClass = petsClass("NoDefault")
)

func intOrNull(p *int32) string {
	if p == nil {
		return "null"
	}
	return java.IntToString(*p)
}

type BaseEntity struct {
	java.Object
	id *int32
}

func (e *BaseEntity) base() *BaseEntity { return e }
func (e *BaseEntity) isNew() bool       { return e.id == nil }

type entity interface{ base() *BaseEntity }

type NamedEntity struct {
	BaseEntity
	name string
}

func (e *NamedEntity) named() *NamedEntity { return e }
func (e *NamedEntity) ToString() string {
	return java.GetClass(e.Self()).GetSimpleName() + "(" + intOrNull(e.id) + "," + text(e.name) + ")"
}

type Person struct {
	BaseEntity
	firstName, lastName string
}

func (p *Person) person() *Person { return p }

// petLike is a Pet or a subclass of it.
type petLike interface {
	pet() *Pet
	ToString() string
}

type Owner struct {
	Person
	address, city, telephone string
	pets                     []petLike
}

func (o *Owner) Class_() *java.Class { return ownerClass }

func newOwner() *Owner {
	o := &Owner{address: java.NullString, city: java.NullString, telephone: java.NullString}
	o.firstName, o.lastName = java.NullString, java.NullString
	o.SetSelf(o)
	return o
}

func ownerOf(id *int32, first, last, address, city, telephone string) *Owner {
	o := newOwner()
	o.id, o.firstName, o.lastName, o.address, o.city, o.telephone = id, first, last, address, city, telephone
	return o
}

// getPets is Owner.getPets: sorted by name, ignoring case.
func (o *Owner) getPets() java.List {
	sorted := append([]petLike{}, o.pets...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return strings.ToLower(sorted[i].pet().name) < strings.ToLower(sorted[j].pet().name)
	})
	items := make([]any, len(sorted))
	for i, p := range sorted {
		items[i] = p
	}
	return java.CollectionsUnmodifiableList(java.ArraysAsList(items))
}

func (o *Owner) addPet(p petLike) {
	o.pets = append(o.pets, p)
	p.pet().owner = o
}

func (o *Owner) ToString() string {
	return "Owner(" + intOrNull(o.id) + "," + text(o.firstName) + "," + text(o.lastName) + "," + text(o.address) + "," +
		text(o.city) + "," + text(o.telephone) + ",pets=" + java.ToString(o.getPets()) + ")"
}

type PetType struct{ NamedEntity }

func (t *PetType) Class_() *java.Class { return petTypeClass }

func newPetType() *PetType {
	t := &PetType{}
	t.name = java.NullString
	t.SetSelf(t)
	return t
}

type Pet struct {
	NamedEntity
	birthDate *java.LocalDate
	typ       *PetType
	owner     *Owner
	visits    []*Visit
}

func (p *Pet) Class_() *java.Class { return petClass }
func (p *Pet) pet() *Pet           { return p }

func newPet() *Pet {
	p := &Pet{}
	p.name = java.NullString
	p.SetSelf(p)
	return p
}

// getVisits is Pet.getVisits: latest first.
func (p *Pet) getVisits() java.List {
	sorted := append([]*Visit{}, p.visits...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].date.CompareTo(sorted[j].date) > 0 })
	items := make([]any, len(sorted))
	for i, v := range sorted {
		items[i] = v
	}
	return java.CollectionsUnmodifiableList(java.ArraysAsList(items))
}

func (p *Pet) addVisit(v *Visit) {
	p.visits = append(p.visits, v)
	v.pet = p.Self().(petLike)
}

func dateText(d *java.LocalDate) string {
	if d == nil {
		return "null"
	}
	return d.ToString()
}

func (p *Pet) ToString() string {
	typ := "null"
	if p.typ != nil {
		typ = p.typ.ToString()
	}
	owner := "null"
	if p.owner != nil {
		owner = intOrNull(p.owner.id)
	}
	return "Pet(" + intOrNull(p.id) + "," + text(p.name) + "," + dateText(p.birthDate) + ",type=" + typ + ",owner=" + owner +
		",visits=" + java.ToString(p.getVisits()) + ")"
}

type Visit struct {
	BaseEntity
	date        *java.LocalDate
	description string
	pet         petLike
}

func (v *Visit) Class_() *java.Class { return visitClass }

func newVisit() *Visit {
	v := &Visit{description: java.NullString}
	v.SetSelf(v)
	return v
}

func (v *Visit) ToString() string {
	pet := "null"
	if v.pet != nil {
		pet = intOrNull(v.pet.pet().id)
	}
	return "Visit(" + intOrNull(v.id) + "," + dateText(v.date) + "," + text(v.description) + ",pet=" + pet + ")"
}

type JdbcPet struct {
	Pet
	typeId, ownerId int32
}

func (p *JdbcPet) Class_() *java.Class { return jdbcPetClass }

func newJdbcPet() *JdbcPet {
	p := &JdbcPet{}
	p.name = java.NullString
	p.SetSelf(p)
	return p
}

func (p *JdbcPet) ToString() string {
	return "JdbcPet(" + intOrNull(p.id) + "," + text(p.name) + "," + dateText(p.birthDate) + ",typeId=" + java.IntToString(p.typeId) +
		",ownerId=" + java.IntToString(p.ownerId) + ",visits=" + java.ToString(p.getVisits()) + ")"
}

// jdbcPetRowMapper is the pilot's JdbcPetRowMapper, recording the row
// numbers it is given.
type jdbcPetRowMapper struct{ rows java.List }

func newJdbcPetRowMapper() *jdbcPetRowMapper { return &jdbcPetRowMapper{rows: java.NewArrayList()} }

func (m *jdbcPetRowMapper) MapRow(th *java.Thread, rs *jdbc.ResultSet, rowNum int32) any {
	m.rows.Add(java.BoxInt(rowNum))
	pet := newJdbcPet()
	pet.id = java.BoxInt(rs.GetIntL("pets_id"))
	pet.name = rs.GetStringL("name")
	pet.birthDate, _ = rs.GetObjectClassL("birth_date", java.JDKClass("java.time.LocalDate")).(*java.LocalDate)
	pet.typeId = rs.GetIntL("type_id")
	pet.ownerId = rs.GetIntL("owner_id")
	return pet
}

// jdbcVisitRowMapper is the pilot's JdbcVisitRowMapper.
type jdbcVisitRowMapper struct{ rows java.List }

func newJdbcVisitRowMapper() *jdbcVisitRowMapper {
	return &jdbcVisitRowMapper{rows: java.NewArrayList()}
}

func (m *jdbcVisitRowMapper) MapRow(th *java.Thread, rs *jdbc.ResultSet, row int32) any {
	m.rows.Add(java.BoxInt(row))
	visit := newVisit()
	visit.id = java.BoxInt(rs.GetIntL("visit_id"))
	visit.date, _ = rs.GetObjectClassL("visit_date", java.JDKClass("java.time.LocalDate")).(*java.LocalDate)
	visit.description = rs.GetStringL("description")
	return visit
}

// JdbcPetVisitExtractor is the pilot's class of that name: it extends
// OneToManyResultSetExtractor and defines its three abstract methods.
type JdbcPetVisitExtractor struct {
	jdbc.OneToManyResultSetExtractor
}

func newPetVisitExtractor() *JdbcPetVisitExtractor {
	return newPetVisitExtractorWith(newJdbcPetRowMapper(), newJdbcVisitRowMapper(), nil)
}

func newPetVisitExtractorWith(root *jdbcPetRowMapper, child *jdbcVisitRowMapper, expected *jdbc.ExpectedResults) *JdbcPetVisitExtractor {
	e := &JdbcPetVisitExtractor{}
	e.SetSelf(e)
	var rootMapper, childMapper jdbc.RowMapper
	if root != nil {
		rootMapper = root.MapRow
	}
	if child != nil {
		childMapper = child.MapRow
	}
	e.InitExpected(rootMapper, childMapper, expected)
	return e
}

func (e *JdbcPetVisitExtractor) MapPrimaryKey(th *java.Thread, rs *jdbc.ResultSet) any {
	return java.BoxInt(rs.GetIntL("pets_id"))
}

func (e *JdbcPetVisitExtractor) MapForeignKey(th *java.Thread, rs *jdbc.ResultSet) any {
	if rs.GetObjectL("visits_pet_id") == nil {
		return nil
	}
	return java.BoxInt(rs.GetIntL("visits_pet_id"))
}

func (e *JdbcPetVisitExtractor) AddChild(th *java.Thread, root, child any) {
	root.(*JdbcPet).addVisit(child.(*Visit))
}

// Gadget is Pets.Gadget: a bean with primitive, boxed, enum and
// temporal properties.
type Gadget struct {
	java.Object
	id           int32
	name         string
	qty          *int32
	price        *java.BigDecimal
	made         *java.LocalDate
	madeAt       *java.LocalDateTime
	active       bool
	weight       float64
	big          int64
	small        int16
	code         string
	colour       *jdbctest.Colour
	readOnlyNote string
}

func (g *Gadget) Class_() *java.Class { return gadgetClass }

func newGadget() *Gadget {
	g := &Gadget{name: java.NullString, code: java.NullString, readOnlyNote: "ro"}
	g.SetSelf(g)
	return g
}

func (g *Gadget) ToString() string {
	madeAt := "null"
	if g.madeAt != nil {
		madeAt = g.madeAt.ToString()
	}
	colour := "null"
	if g.colour != nil {
		colour = g.colour.ToString()
	}
	return "Gadget(" + java.IntToString(g.id) + "," + text(g.name) + "," + intOrNull(g.qty) + "," + decimalText(g.price) + "," +
		dateText(g.made) + "," + madeAt + "," + boolText(g.active) + "," + java.DoubleToString(g.weight) + "," +
		java.LongToString(g.big) + "," + java.IntToString(int32(g.small)) + "," + text(g.code) + "," + colour + ")"
}

// NoDefault is Pets.NoDefault: no no-argument constructor.
type NoDefault struct {
	java.Object
	name string
}

func (n *NoDefault) Class_() *java.Class { return noDefaultClass }

// Descriptor helpers: the property accessors a generator emits.

func ptrOrNil[T any](p *T) any {
	if p == nil {
		return nil
	}
	return p
}

func as[T any](v any) *T {
	p, _ := v.(*T)
	return p
}

var (
	intType      = java.JDKClass("int")
	integerType  = java.JDKClass("java.lang.Integer")
	booleanType  = java.JDKClass("boolean")
	stringType   = java.JDKClass("java.lang.String")
	listType     = java.JDKClass("java.util.List")
	localDate    = java.JDKClass("java.time.LocalDate")
	localDateTim = java.JDKClass("java.time.LocalDateTime")
)

// baseProperties are BaseEntity's: id, and the read-only "new".
func baseProperties() []jdbc.BeanProperty {
	return []jdbc.BeanProperty{
		{Name: "id", Type: integerType,
			Get: func(b any) any { return ptrOrNil(b.(entity).base().id) },
			Set: func(b any, v any) { b.(entity).base().id = as[int32](v) }},
		{Name: "new", Type: booleanType, Get: func(b any) any { return java.BoxBool(b.(entity).base().isNew()) }},
	}
}

func nameProperty() jdbc.BeanProperty {
	type namedEntity interface{ named() *NamedEntity }
	return jdbc.BeanProperty{Name: "name", Type: stringType,
		Get: func(b any) any { return java.SAny(b.(namedEntity).named().name) },
		Set: func(b any, v any) { b.(namedEntity).named().name = java.AStr(v) }}
}

func stringProperty[T any](name string, field func(*T) *string) jdbc.BeanProperty {
	return jdbc.BeanProperty{Name: name, Type: stringType,
		Get: func(b any) any { return java.SAny(*field(b.(*T))) },
		Set: func(b any, v any) { *field(b.(*T)) = java.AStr(v) }}
}

// petProperties are Pet's own, for Pet and JdbcPet.
func petProperties() []jdbc.BeanProperty {
	return []jdbc.BeanProperty{
		{Name: "birthDate", Type: localDate,
			Get: func(b any) any { return ptrOrNil(b.(petLike).pet().birthDate) },
			Set: func(b any, v any) { b.(petLike).pet().birthDate = as[java.LocalDate](v) }},
		{Name: "type", Type: petTypeClass,
			Get: func(b any) any { return ptrOrNil(b.(petLike).pet().typ) },
			Set: func(b any, v any) { b.(petLike).pet().typ = as[PetType](v) }},
		{Name: "owner", Type: ownerClass,
			Get: func(b any) any { return ptrOrNil(b.(petLike).pet().owner) },
			Set: func(b any, v any) { b.(petLike).pet().owner = as[Owner](v) }},
		{Name: "visits", Type: listType,
			Get: func(b any) any { return b.(petLike).pet().getVisits() },
			Set: func(b any, v any) {
				p := b.(petLike).pet()
				p.visits = nil
				for _, item := range v.(java.List).ToArray() {
					p.visits = append(p.visits, item.(*Visit))
				}
			}},
	}
}

func init() {
	personProperties := []jdbc.BeanProperty{
		{Name: "firstName", Type: stringType,
			Get: func(b any) any { return java.SAny(b.(*Owner).firstName) },
			Set: func(b any, v any) { b.(*Owner).firstName = java.AStr(v) }},
		{Name: "lastName", Type: stringType,
			Get: func(b any) any { return java.SAny(b.(*Owner).lastName) },
			Set: func(b any, v any) { b.(*Owner).lastName = java.AStr(v) }},
	}
	owner := append(baseProperties(), personProperties...)
	owner = append(owner,
		stringProperty("address", func(o *Owner) *string { return &o.address }),
		stringProperty("city", func(o *Owner) *string { return &o.city }),
		stringProperty("telephone", func(o *Owner) *string { return &o.telephone }),
		jdbc.BeanProperty{Name: "pets", Type: listType,
			Get: func(b any) any { return b.(*Owner).getPets() },
			Set: func(b any, v any) {
				o := b.(*Owner)
				o.pets = nil
				for _, item := range v.(java.List).ToArray() {
					o.pets = append(o.pets, item.(petLike))
				}
			}})
	jdbc.RegisterBean(&jdbc.BeanInfo{Class: ownerClass, New: func() any { return newOwner() }, Properties: owner})

	jdbc.RegisterBean(&jdbc.BeanInfo{Class: petTypeClass, New: func() any { return newPetType() },
		Properties: append(baseProperties(), nameProperty())})

	pet := append(append(baseProperties(), nameProperty()), petProperties()...)
	jdbc.RegisterBean(&jdbc.BeanInfo{Class: petClass, New: func() any { return newPet() }, Properties: pet})

	jdbcPet := append(append(baseProperties(), nameProperty()), petProperties()...)
	jdbcPet = append(jdbcPet,
		jdbc.BeanProperty{Name: "typeId", Type: intType,
			Get: func(b any) any { return java.BoxInt(b.(*JdbcPet).typeId) },
			Set: func(b any, v any) { b.(*JdbcPet).typeId = *v.(*int32) }},
		jdbc.BeanProperty{Name: "ownerId", Type: intType,
			Get: func(b any) any { return java.BoxInt(b.(*JdbcPet).ownerId) },
			Set: func(b any, v any) { b.(*JdbcPet).ownerId = *v.(*int32) }})
	jdbc.RegisterBean(&jdbc.BeanInfo{Class: jdbcPetClass, New: func() any { return newJdbcPet() }, Properties: jdbcPet})

	visit := append(baseProperties(),
		jdbc.BeanProperty{Name: "date", Type: localDate,
			Get: func(b any) any { return ptrOrNil(b.(*Visit).date) },
			Set: func(b any, v any) { b.(*Visit).date = as[java.LocalDate](v) }},
		stringProperty("description", func(v *Visit) *string { return &v.description }),
		jdbc.BeanProperty{Name: "pet", Type: petClass,
			Get: func(b any) any {
				if p := b.(*Visit).pet; p != nil {
					return p
				}
				return nil
			},
			Set: func(b any, v any) { b.(*Visit).pet, _ = v.(petLike) }})
	jdbc.RegisterBean(&jdbc.BeanInfo{Class: visitClass, New: func() any { return newVisit() }, Properties: visit})

	jdbc.RegisterBean(&jdbc.BeanInfo{Class: gadgetClass, New: func() any { return newGadget() }, Properties: []jdbc.BeanProperty{
		{Name: "id", Type: intType,
			Get: func(b any) any { return java.BoxInt(b.(*Gadget).id) },
			Set: func(b any, v any) { b.(*Gadget).id = *v.(*int32) }},
		stringProperty("name", func(g *Gadget) *string { return &g.name }),
		{Name: "qty", Type: integerType,
			Get: func(b any) any { return ptrOrNil(b.(*Gadget).qty) },
			Set: func(b any, v any) { b.(*Gadget).qty = as[int32](v) }},
		{Name: "price", Type: bigDecimalClass,
			Get: func(b any) any { return ptrOrNil(b.(*Gadget).price) },
			Set: func(b any, v any) { b.(*Gadget).price = as[java.BigDecimal](v) }},
		{Name: "made", Type: localDate,
			Get: func(b any) any { return ptrOrNil(b.(*Gadget).made) },
			Set: func(b any, v any) { b.(*Gadget).made = as[java.LocalDate](v) }},
		{Name: "madeAt", Type: localDateTim,
			Get: func(b any) any { return ptrOrNil(b.(*Gadget).madeAt) },
			Set: func(b any, v any) { b.(*Gadget).madeAt = as[java.LocalDateTime](v) }},
		{Name: "active", Type: booleanType,
			Get: func(b any) any { return java.BoxBool(b.(*Gadget).active) },
			Set: func(b any, v any) { b.(*Gadget).active = *v.(*bool) }},
		{Name: "weight", Type: java.JDKClass("double"),
			Get: func(b any) any { return java.BoxDouble(b.(*Gadget).weight) },
			Set: func(b any, v any) { b.(*Gadget).weight = *v.(*float64) }},
		{Name: "big", Type: java.JDKClass("long"),
			Get: func(b any) any { return java.BoxLong(b.(*Gadget).big) },
			Set: func(b any, v any) { b.(*Gadget).big = *v.(*int64) }},
		{Name: "small", Type: java.JDKClass("short"),
			Get: func(b any) any { return java.BoxShort(b.(*Gadget).small) },
			Set: func(b any, v any) { b.(*Gadget).small = *v.(*int16) }},
		stringProperty("code", func(g *Gadget) *string { return &g.code }),
		{Name: "colour", Type: jdbctest.ColourClass,
			Get: func(b any) any { return ptrOrNil(b.(*Gadget).colour) },
			Set: func(b any, v any) { b.(*Gadget).colour = as[jdbctest.Colour](v) }},
		{Name: "readOnlyNote", Type: stringType, Get: func(b any) any { return java.SAny(b.(*Gadget).readOnlyNote) }},
	}})

	jdbc.RegisterBean(&jdbc.BeanInfo{Class: noDefaultClass, Properties: []jdbc.BeanProperty{
		{Name: "name", Type: stringType, Get: func(b any) any { return java.SAny(b.(*NoDefault).name) }},
	}})
}
