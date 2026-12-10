// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// The exceptions of spring-beans that row mapping raises
// (org.springframework.beans). They are not data access exceptions:
// JdbcTemplate lets them through as they are.

// BeansException is org.springframework.beans.BeansException.
type BeansException struct{ tx.NestedRuntimeException }

var beansExceptionClass = java.JDKClass("org.springframework.beans.BeansException")

func (e *BeansException) As_BeansException() *BeansException { return e }
func (e *BeansException) Class_() *java.Class                { return beansExceptionClass }

// PropertyAccessException is
// org.springframework.beans.PropertyAccessException.
type PropertyAccessException struct{ BeansException }

var propertyAccessExceptionClass = java.JDKClass("org.springframework.beans.PropertyAccessException")

func (e *PropertyAccessException) As_PropertyAccessException() *PropertyAccessException { return e }
func (e *PropertyAccessException) Class_() *java.Class                                  { return propertyAccessExceptionClass }

// TypeMismatchException is org.springframework.beans.TypeMismatchException:
// a value that cannot become a property's type.
type TypeMismatchException struct{ PropertyAccessException }

var typeMismatchExceptionClass = java.JDKClass("org.springframework.beans.TypeMismatchException")

func (e *TypeMismatchException) As_TypeMismatchException() *TypeMismatchException { return e }
func (e *TypeMismatchException) Class_() *java.Class                              { return typeMismatchExceptionClass }

// FatalBeanException is org.springframework.beans.FatalBeanException.
type FatalBeanException struct{ BeansException }

var fatalBeanExceptionClass = java.JDKClass("org.springframework.beans.FatalBeanException")

func (e *FatalBeanException) As_FatalBeanException() *FatalBeanException { return e }
func (e *FatalBeanException) Class_() *java.Class                        { return fatalBeanExceptionClass }

// BeanInstantiationException is
// org.springframework.beans.BeanInstantiationException.
type BeanInstantiationException struct{ FatalBeanException }

var beanInstantiationExceptionClass = java.JDKClass("org.springframework.beans.BeanInstantiationException")

func (e *BeanInstantiationException) As_BeanInstantiationException() *BeanInstantiationException {
	return e
}
func (e *BeanInstantiationException) Class_() *java.Class { return beanInstantiationExceptionClass }

// noSuchMethodException is java.lang.NoSuchMethodException, the cause
// of a BeanInstantiationException for a class without a no-argument
// constructor.
type noSuchMethodException struct{ java.Exception }

var noSuchMethodExceptionClass = java.JDKClass("java.lang.NoSuchMethodException")

func (e *noSuchMethodException) Class_() *java.Class { return noSuchMethodExceptionClass }

// BeanPropertyMapper is Spring's BeanPropertyRowMapper: each column
// sets the property of its name (ignoring case and spaces) or of the
// name its underscores make. The class's properties come from its
// registered descriptors (RegisterBean).
//
// A column value is read with the JDBC getter of the property's type
// and then converted as Spring's BeanWrapper converts it; a value that
// cannot become the property's type (NULL for a primitive, a name that
// is no constant of an enum) is a TypeMismatchException. A conversion
// outside those the fixtures show is refused by name. Fixtures:
// jdbc/bean-row-mapper, jdbc/pilot-owner-save.
type BeanPropertyMapper struct {
	java.Object
	mapped              *java.Class
	info                *BeanInfo
	checkFullyPopulated bool
	primitivesDefaulted bool
	// byColumn maps a lower-cased or underscored property name to the
	// property; names holds the writable property names.
	byColumn map[string]*BeanProperty
	names    java.Set
}

var beanPropertyRowMapperClass = java.JDKClass("org.springframework.jdbc.core.BeanPropertyRowMapper")

func (m *BeanPropertyMapper) Class_() *java.Class { return beanPropertyRowMapperClass }

// NewBeanPropertyMapper is new BeanPropertyRowMapper<>(): without a
// class until SetMappedClass.
func NewBeanPropertyMapper() *BeanPropertyMapper {
	m := &BeanPropertyMapper{}
	m.SetSelf(m)
	return m
}

// BeanPropertyRowMapperValue is the Go type of an expression whose
// static type is BeanPropertyRowMapper: the mapper itself or an object
// of an application class that extends it.
type BeanPropertyRowMapperValue interface {
	RowMapper
	As_BeanPropertyMapper() *BeanPropertyMapper
}

// Init is new BeanPropertyRowMapper<>(): without a class until
// SetMappedClass.
func (m *BeanPropertyMapper) Init() {}

// InitClass is new BeanPropertyRowMapper<>(mappedClass).
func (m *BeanPropertyMapper) InitClass(mapped *java.Class) { m.initialize(mapped) }

// InitChecked is new BeanPropertyRowMapper<>(mappedClass,
// checkFullyPopulated).
func (m *BeanPropertyMapper) InitChecked(mapped *java.Class, checkFullyPopulated bool) {
	m.initialize(mapped)
	m.checkFullyPopulated = checkFullyPopulated
}

// As_BeanPropertyMapper is the instanceof test of the class.
func (m *BeanPropertyMapper) As_BeanPropertyMapper() *BeanPropertyMapper { return m }

// NewBeanPropertyMapperClass is new BeanPropertyRowMapper<>(mappedClass)
// and BeanPropertyRowMapper.newInstance(mappedClass).
func NewBeanPropertyMapperClass(mapped *java.Class) *BeanPropertyMapper {
	m := NewBeanPropertyMapper()
	m.initialize(mapped)
	return m
}

// NewBeanPropertyMapperChecked is new BeanPropertyRowMapper<>(mappedClass,
// checkFullyPopulated).
func NewBeanPropertyMapperChecked(mapped *java.Class, checkFullyPopulated bool) *BeanPropertyMapper {
	m := NewBeanPropertyMapperClass(mapped)
	m.checkFullyPopulated = checkFullyPopulated
	return m
}

// BeanPropertyRowMapper is BeanPropertyRowMapper.newInstance(mappedClass)
// as a RowMapper value: what a generated call site passes on.
func BeanPropertyRowMapper(mapped *java.Class) BeanPropertyRowMapperValue {
	return NewBeanPropertyMapperClass(mapped)
}

// BeanPropertyRowMapperChecked is new
// BeanPropertyRowMapper<>(mappedClass, checkFullyPopulated) as a
// RowMapper value.
func BeanPropertyRowMapperChecked(mapped *java.Class, checkFullyPopulated bool) BeanPropertyRowMapperValue {
	return NewBeanPropertyMapperChecked(mapped, checkFullyPopulated)
}

func (m *BeanPropertyMapper) initialize(mapped *java.Class) {
	if mapped == nil {
		illegalArgument("Mapped class must not be null")
	}
	m.mapped = mapped
	m.info = beanInfo(mapped)
	m.byColumn = map[string]*BeanProperty{}
	m.names = java.NewHashSet()
	for i := range m.info.Properties {
		p := &m.info.Properties[i]
		if p.Set == nil {
			continue
		}
		m.byColumn[java.StringToLowerCase(p.Name)] = p
		m.byColumn[propertyToUnderscore(p.Name)] = p
		m.names.Add(p.Name)
	}
}

// SetMappedClass is setMappedClass: once.
func (m *BeanPropertyMapper) SetMappedClass(mapped *java.Class) {
	if m.mapped == nil {
		m.initialize(mapped)
		return
	}
	if m.mapped != mapped {
		invalidAPIUsage("The mapped class can not be reassigned to map to " + mapped.ToString() +
			" since it is already providing mapping for " + m.mapped.ToString())
	}
}

// GetMappedClass is getMappedClass.
func (m *BeanPropertyMapper) GetMappedClass() *java.Class { return m.mapped }

// SetCheckFullyPopulated and IsCheckFullyPopulated: whether every
// writable property must have a column.
func (m *BeanPropertyMapper) SetCheckFullyPopulated(on bool) { m.checkFullyPopulated = on }
func (m *BeanPropertyMapper) IsCheckFullyPopulated() bool    { return m.checkFullyPopulated }

// SetPrimitivesDefaultedForNullValue and
// IsPrimitivesDefaultedForNullValue: whether NULL for a primitive
// property leaves the property's default.
func (m *BeanPropertyMapper) SetPrimitivesDefaultedForNullValue(on bool) { m.primitivesDefaulted = on }
func (m *BeanPropertyMapper) IsPrimitivesDefaultedForNullValue() bool    { return m.primitivesDefaulted }

// instantiate is BeanUtils.instantiateClass.
func (m *BeanPropertyMapper) instantiate() any {
	if m.mapped == nil {
		illegalState("Mapped class was not specified")
	}
	if m.info.New == nil {
		cause := java.New1((*noSuchMethodException).InitM, m.mapped.GetName()+".<init>()")
		throwJava(java.New2((*BeanInstantiationException).InitMC,
			"Failed to instantiate ["+m.mapped.GetName()+"]: No default constructor found", java.Throwable(cause)))
	}
	return m.info.New()
}

// MapRow is mapRow.
func (m *BeanPropertyMapper) MapRow(th *java.Thread, rs *ResultSet, rowNum int32) any {
	bean := m.instantiate()
	md := rs.GetMetaData()
	var populated java.Set
	if m.checkFullyPopulated {
		populated = java.NewHashSet()
	}
	for index := int32(1); index <= md.GetColumnCount(); index++ {
		column := md.GetColumnLabel(index)
		p := m.byColumn[java.StringToLowerCase(strings.ReplaceAll(column, " ", ""))]
		if p == nil {
			continue
		}
		value := getResultSetValueTyped(rs, index, p.Type)
		setBeanProperty(bean, p, value, m.primitivesDefaulted)
		if populated != nil {
			populated.Add(p.Name)
		}
	}
	if populated != nil && !populated.Equals(m.names) {
		invalidAPIUsage("Given ResultSet does not contain all properties necessary to populate object of " +
			m.mapped.ToString() + ": " + java.ToString(m.names))
	}
	return bean
}

// setBeanProperty is BeanWrapper.setPropertyValue for a value read
// from a column.
func setBeanProperty(bean any, p *BeanProperty, value any, nullLeavesPrimitive bool) {
	var converted any
	thrown := catch(func() {
		if p.Type.GetName() == "java.util.Optional" {
			converted = convertForBeanProperty(value, p)
			return
		}
		converted = beanConvert(value, p.Type)
	})
	if thrown != nil {
		failure, ok := java.Caught(thrown).(interface {
			java.Throwable
			As_ConversionFailedException() *ConversionFailedException
		})
		if !ok {
			panic(thrown)
		}
		if value == nil && nullLeavesPrimitive {
			return
		}
		from := "null"
		if value != nil {
			from = className(value)
		}
		throwJava(java.New2((*TypeMismatchException).InitMC, "Failed to convert property value of type '"+from+
			"' to required type '"+p.Type.GetName()+"' for property '"+p.Name+"'; "+failure.GetMessage(), java.Throwable(failure)))
	}
	p.Set(bean, converted)
}

// beanConvert is the conversion a BeanWrapper applies to a column
// value for a property of the given type.
func beanConvert(value any, target *java.Class) any {
	if value != nil && target.IsEnum() {
		// IntegerToEnumConverterFactory: a number is the constant's
		// ordinal.
		if n, ok := value.(*int32); ok {
			constants := target.GetEnumConstants()
			if *n < 0 || int(*n) >= len(constants) {
				cause := java.New1((*java.ArrayIndexOutOfBoundsException).InitM,
					"Index "+java.IntToString(*n)+" out of bounds for length "+java.IntToString(int32(len(constants))))
				throwJava(java.New2((*ConversionFailedException).InitMC,
					"Failed to convert from type [java.lang.Integer] to type ["+target.GetName()+"] for value ["+
						java.IntToString(*n)+"]", java.Throwable(cause)))
			}
			return constants[*n]
		}
	}
	return convertForProperty(value, target)
}

// propertyPath reads a property, or a path of properties separated by
// dots ("pet.id"), as BeanWrapper does. ok is false when a step of the
// path is not a readable property or passes through null.
func propertyPath(bean any, path string) (value any, typ *java.Class, ok bool) {
	value, typ, failure, _ := resolvePath(bean, path)
	return value, typ, failure == pathOK
}

// Why a property path could not be read.
const (
	pathOK = iota
	pathNotReadable
	// pathNullNested: a property before the last is null
	// (AbstractNestablePropertyAccessor.getNestedPropertyAccessor).
	pathNullNested
)

// resolvePath walks a property path as BeanWrapperImpl does. On
// pathNullNested, at is the path up to the null property ("inner").
// A nested bean of a class with no descriptors is refused by name.
func resolvePath(bean any, path string) (value any, typ *java.Class, failure int, at string) {
	current := bean
	steps := strings.Split(path, ".")
	for i, step := range steps {
		if i > 0 && (current == nil || isEmptyOptional(current)) {
			return nil, nil, pathNullNested, strings.Join(steps[:i], ".")
		}
		if o, ok := current.(*java.Optional); ok {
			current = o.Get()
		}
		class := java.GetClass(current)
		if step == "class" {
			current, typ = class, java.JDKClass("java.lang.Class")
			continue
		}
		info := beanInfo(class)
		p := info.property(step)
		if p == nil || p.Get == nil {
			return nil, nil, pathNotReadable, ""
		}
		current, typ = p.Get(current), p.Type
	}
	return current, typ, pathOK, ""
}

func isEmptyOptional(v any) bool {
	o, ok := v.(*java.Optional)
	return ok && !o.IsPresent()
}

// InvalidPropertyException is
// org.springframework.beans.InvalidPropertyException, and
// NullValueInNestedPathException its subclass for a path through a
// null property.
type InvalidPropertyException struct{ FatalBeanException }

var invalidPropertyExceptionClass = java.JDKClass("org.springframework.beans.InvalidPropertyException")

func (e *InvalidPropertyException) As_InvalidPropertyException() *InvalidPropertyException { return e }
func (e *InvalidPropertyException) Class_() *java.Class                                    { return invalidPropertyExceptionClass }

type NullValueInNestedPathException struct{ InvalidPropertyException }

var nullValueInNestedPathExceptionClass = java.JDKClass("org.springframework.beans.NullValueInNestedPathException")

func (e *NullValueInNestedPathException) As_NullValueInNestedPathException() *NullValueInNestedPathException {
	return e
}
func (e *NullValueInNestedPathException) Class_() *java.Class {
	return nullValueInNestedPathExceptionClass
}

// throwNullValueInNestedPath is new NullValueInNestedPathException(rootClass, path).
func throwNullValueInNestedPath(root *java.Class, path string) {
	throwJava(java.New1((*NullValueInNestedPathException).InitM,
		"Invalid property '"+path+"' of bean class ["+root.GetName()+"]: Value of nested property '"+path+"' is null"))
}

// ExpectedResults is OneToManyResultSetExtractor.ExpectedResults.
type ExpectedResults struct{ java.Enum }

var expectedResultsClass *java.Class

func (e *ExpectedResults) Class_() *java.Class { return expectedResultsClass }

func newExpectedResults(name string, ordinal int32) *ExpectedResults {
	e := &ExpectedResults{}
	e.SetSelf(e)
	e.InitEnum(name, ordinal)
	return e
}

// The ExpectedResults constants.
var (
	ExpectedResultsAny           = newExpectedResults("ANY", 0)
	ExpectedResultsOneAndOnlyOne = newExpectedResults("ONE_AND_ONLY_ONE", 1)
	ExpectedResultsOneOrNone     = newExpectedResults("ONE_OR_NONE", 2)
	ExpectedResultsAtLeastOne    = newExpectedResults("AT_LEAST_ONE", 3)
)

// ExpectedResultsValues is ExpectedResults.values().
func ExpectedResultsValues() []*ExpectedResults {
	return []*ExpectedResults{ExpectedResultsAny, ExpectedResultsOneAndOnlyOne, ExpectedResultsOneOrNone, ExpectedResultsAtLeastOne}
}

func init() {
	expectedResultsClass = java.NewEnumClass("org.springframework.data.jdbc.core.OneToManyResultSetExtractor$ExpectedResults",
		"ExpectedResults", func() []any {
			return []any{ExpectedResultsAny, ExpectedResultsOneAndOnlyOne, ExpectedResultsOneOrNone, ExpectedResultsAtLeastOne}
		})
}

// OneToManyResultSetExtractor is the abstract class of that name in
// spring-data-jdbc-core (org.springframework.data.jdbc.core): a
// ResultSetExtractor for a join of parents and children ordered by
// parent, giving each parent once with its children added.
//
// An application class embeds it and defines the three methods the
// Java class leaves abstract, which ExtractData calls on the object
// itself:
//
//	MapPrimaryKey(th *java.Thread, rs *jdbc.ResultSet) any
//	MapForeignKey(th *java.Thread, rs *jdbc.ResultSet) any
//	AddChild(th *java.Thread, root, child any)
//
// Fixtures: jdbc/one-to-many-extractor, jdbc/pilot-owner-save.
type OneToManyResultSetExtractor struct {
	java.Object
	// ExpectedResults, RootMapper and ChildMapper are the Java class's
	// protected fields.
	ExpectedResults *ExpectedResults
	RootMapper      RowMapper
	ChildMapper     RowMapper
}

var oneToManyResultSetExtractorClass = java.JDKClass("org.springframework.data.jdbc.core.OneToManyResultSetExtractor")

func (e *OneToManyResultSetExtractor) As_OneToManyResultSetExtractor() *OneToManyResultSetExtractor {
	return e
}
func (e *OneToManyResultSetExtractor) Class_() *java.Class { return oneToManyResultSetExtractorClass }

// Init is OneToManyResultSetExtractor(rootMapper, childMapper).
func (e *OneToManyResultSetExtractor) Init(rootMapper, childMapper RowMapper) {
	e.InitExpected(rootMapper, childMapper, nil)
}

// InitExpected is OneToManyResultSetExtractor(rootMapper, childMapper,
// expectedResults); nil expects any number of results.
func (e *OneToManyResultSetExtractor) InitExpected(rootMapper, childMapper RowMapper, expected *ExpectedResults) {
	if rootMapper == nil {
		illegalArgument("Root RowMapper must not be null!")
	}
	if childMapper == nil {
		illegalArgument("Child RowMapper must not be null!")
	}
	if expected == nil {
		expected = ExpectedResultsAny
	}
	e.RootMapper, e.ChildMapper, e.ExpectedResults = rootMapper, childMapper, expected
}

// OneToManyExtractor is the Go type of an expression whose static type
// is OneToManyResultSetExtractor: an object of an application class
// that extends it, with the three methods the Java class leaves
// abstract. It is a ResultSetExtractor.
type OneToManyExtractor interface {
	ResultSetExtractor
	As_OneToManyResultSetExtractor() *OneToManyResultSetExtractor
	MapPrimaryKey(th *java.Thread, rs *ResultSet) any
	MapForeignKey(th *java.Thread, rs *ResultSet) any
	AddChild(th *java.Thread, root, child any)
}

// ExtractData is extractData as ResultSetExtractor declares it.
func (e *OneToManyResultSetExtractor) ExtractData(th *java.Thread, rs *ResultSet) any {
	return e.ExtractDataList(th, rs)
}

// ExtractDataList is extractData with the class's own result type.
// Both mappers are given the number of the row they read, counted
// from one.
func (e *OneToManyResultSetExtractor) ExtractDataList(th *java.Thread, rs *ResultSet) java.List {
	hooks, ok := e.Self().(OneToManyExtractor)
	if !ok {
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: " + className(e.Self()) +
			" extends OneToManyResultSetExtractor without MapPrimaryKey, MapForeignKey and AddChild"))
	}
	results := java.NewArrayList()
	row := int32(0)
	more := rs.Next()
	if more {
		row++
	}
	for more {
		root := e.RootMapper.MapRow(th, rs, row)
		primaryKey := hooks.MapPrimaryKey(th, rs)
		if hooks.MapForeignKey(th, rs) != nil {
			for more && java.Equals(java.NN(primaryKey, `Cannot invoke "Object.equals(Object)" because "primaryKey" is null`),
				hooks.MapForeignKey(th, rs)) {
				hooks.AddChild(th, root, e.ChildMapper.MapRow(th, rs, row))
				more = rs.Next()
				if more {
					row++
				}
			}
		} else {
			more = rs.Next()
			if more {
				row++
			}
		}
		results.Add(root)
	}
	size := results.Size()
	if (e.ExpectedResults == ExpectedResultsOneAndOnlyOne || e.ExpectedResults == ExpectedResultsOneOrNone) && size > 1 {
		throwJava(dao.NewIncorrectResultSize(1, size))
	}
	if (e.ExpectedResults == ExpectedResultsOneAndOnlyOne || e.ExpectedResults == ExpectedResultsAtLeastOne) && size < 1 {
		throwJava(dao.NewIncorrectResultSize(1, 0))
	}
	return results
}
