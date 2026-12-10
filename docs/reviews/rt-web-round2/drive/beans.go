//go:build jagoreview

package main

import (
	"math/big"

	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/json/witness"
)

// Go mirrors of review2.JsonBeans. A field initialiser or constructor
// body is in the construct function, which is what the pack requires
// before it will read the bean. int is int32, the width the binder uses.

type initBean struct {
	Alpha string
	Zeta  string
	Count int32
}

type ctorBean struct {
	Name string
	N    int32
}

type recBean struct {
	Id string
	N  int32
}

type creatorProps struct {
	A string
	B string
}

type creatorDelegating struct {
	Raw string
}

type accessBean struct {
	Shown     string
	Hidden    string
	WriteOnly string
}

type includeNonNull struct {
	A string
	B string
}

type includeNonEmpty struct {
	A     string
	Items *jsontest.Collection
}

type formatBean struct {
	Day  *jsontest.LocalDate
	Code int32
	Kind string
}

type valueBean struct {
	Code string
}

type inner struct {
	X string
	Y int32
}

type unwrappedBean struct {
	Name  string
	Inner *inner
}

type aliasBean struct {
	Name string
}

type ignoreBean struct {
	Name   string
	Secret string
}

type shapeBean struct {
	Color string
}

type circleBean struct {
	Color string
	R     int32
}

type squareBean struct {
	Color string
	Side  int32
}

type dtoBean struct {
	Id string
}

type optBean struct {
	Label *jsontest.Optional
	N     *int32
}

type numBean struct {
	Dec  *jsontest.BigDecimal
	Big  *big.Int
	F    float32
	D    float64
	Wide int64
	Ch   uint16
	Raw  []byte
	Id   *jsontest.UUID
}

type timeBean struct {
	Date     *jsontest.LocalDate
	DateTime *jsontest.LocalDateTime
	Offset   *jsontest.OffsetDateTime
	Instant  *jsontest.Instant
}

type mapBean struct {
	Str  *jsontest.Map
	Ints *jsontest.Map
}

type nullBean struct {
	N     int32
	Flag  bool
	Items *jsontest.Collection
	S     string
}

type nodeBean struct {
	Name string
	Self *nodeBean
	Next *nodeBean
}

func reviewAccessors() *witness.Accessors {
	b := map[string]*witness.BeanAccessors{
		"review2.JsonBeans$InitBean": jsontest.Bean(jsontest.Construct(func(v *initBean) {
			v.Alpha, v.Zeta, v.Count = "a", "z", 7
		}), nil),
		"review2.JsonBeans$CtorBean": jsontest.Bean(func() *ctorBean {
			v := &ctorBean{Name: jsontest.NullString}
			v.Name, v.N = "ctor", 2
			return v
		}, &witness.BeanAccessors{
			Setters: map[string]func(any, any){
				"method:setName": func(o, val any) {
					s := ""
					if val != nil {
						s = val.(string)
					}
					if s == "boom" {
						panic(&jsontest.Throwable{Class: "java.lang.IllegalArgumentException", Message: "name boom"})
					}
					o.(*ctorBean).Name = s
				},
			},
		}),
		"review2.JsonBeans$Rec": jsontest.Bean(jsontest.Construct[recBean](nil), &witness.BeanAccessors{
			Creators: map[string]func([]any) any{
				"constructor:(java.lang.String,int)": func(a []any) any {
					id := jsontest.NullString
					if a[0] != nil {
						id = a[0].(string)
					}
					n := int32(0)
					if a[1] != nil {
						n = a[1].(int32)
					}
					return &recBean{Id: id, N: n}
				},
			},
		}),
		"review2.JsonBeans$CreatorProps": jsontest.Bean[creatorProps](nil, &witness.BeanAccessors{
			Creators: map[string]func([]any) any{
				"constructor:(java.lang.String,java.lang.String)": func(a []any) any {
					b := strOf(a[1])
					if b == "" || b == jsontest.NullString {
						b = "default-b"
					}
					return &creatorProps{A: strOf(a[0]), B: b}
				},
			},
		}),
		"review2.JsonBeans$CreatorDelegating": jsontest.Bean[creatorDelegating](nil, &witness.BeanAccessors{
			Creators: map[string]func([]any) any{
				"constructor:(java.lang.String)": func(a []any) any {
					return &creatorDelegating{Raw: strOf(a[0])}
				},
			},
		}),
		"review2.JsonBeans$AccessBean":      jsontest.Bean(jsontest.Construct(func(v *accessBean) { v.Shown, v.Hidden = "s", "h" }), nil),
		"review2.JsonBeans$IncludeNonNull":  jsontest.Bean(jsontest.Construct[includeNonNull](nil), nil),
		"review2.JsonBeans$IncludeNonEmpty": jsontest.Bean(jsontest.Construct[includeNonEmpty](nil), nil),
		"review2.JsonBeans$FormatBean":      jsontest.Bean(jsontest.Construct[formatBean](nil), nil),
		"review2.JsonBeans$ValueBean": jsontest.Bean[valueBean](nil, &witness.BeanAccessors{
			Creators: map[string]func([]any) any{
				"constructor:(java.lang.String)": func(a []any) any { return &valueBean{Code: strOf(a[0])} },
			},
			Getters: map[string]func(any) any{
				"method:code": func(o any) any { return o.(*valueBean).Code },
			},
		}),
		"review2.JsonBeans$Inner":         jsontest.Bean(jsontest.Construct[inner](nil), nil),
		"review2.JsonBeans$UnwrappedBean": jsontest.Bean(jsontest.Construct[unwrappedBean](nil), nil),
		"review2.JsonBeans$AliasBean":     jsontest.Bean(jsontest.Construct[aliasBean](nil), nil),
		"review2.JsonBeans$IgnoreBean":    jsontest.Bean(jsontest.Construct[ignoreBean](nil), nil),
		"review2.JsonBeans$Shape":         jsontest.Bean(jsontest.Construct[shapeBean](nil), nil),
		"review2.JsonBeans$Circle":        jsontest.Bean(jsontest.Construct[circleBean](nil), nil),
		"review2.JsonBeans$Square":        jsontest.Bean(jsontest.Construct[squareBean](nil), nil),
		"review2.JsonBeans$Dto":           jsontest.Bean(jsontest.Construct[dtoBean](nil), nil),
		"review2.JsonBeans$OptBean":       jsontest.Bean(jsontest.Construct[optBean](nil), nil),
		"review2.JsonBeans$NumBean":       jsontest.Bean(jsontest.Construct[numBean](nil), nil),
		"review2.JsonBeans$TimeBean":      jsontest.Bean(jsontest.Construct[timeBean](nil), nil),
		"review2.JsonBeans$MapBean":       jsontest.Bean(jsontest.Construct[mapBean](nil), nil),
		"review2.JsonBeans$NullBean":      jsontest.Bean(jsontest.Construct[nullBean](nil), nil),
		"review2.JsonBeans$Node":          jsontest.Bean(jsontest.Construct[nodeBean](nil), nil),
	}
	return &witness.Accessors{Beans: b, Enums: map[string]*witness.EnumAccessors{
		"review2.JsonBeans$FormatBean$Kind": {
			Constants: map[string]any{"Yes": "Yes", "no": "no"},
		},
	}}
}

func strOf(v any) string {
	if v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok || s == jsontest.NullString {
		return ""
	}
	return s
}
