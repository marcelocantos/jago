package main

import (
	"math/big"

	"github.com/marcelocantos/jago/rt/json"
	jt "github.com/marcelocantos/jago/rt/json/jsontest"
)

// Go shapes of the review DTOs. Field names match the Java properties
// the witness names (getName → Name).

type Color struct{ Name string }

var (
	colorRed   = &Color{Name: "RED"}
	colorGreen = &Color{Name: "GREEN"}
	colorBlue  = &Color{Name: "BLUE"}
)

func colorConstants() map[string]any {
	return map[string]any{"RED": colorRed, "GREEN": colorGreen, "BLUE": colorBlue}
}

type Child struct{ City string }

type Form struct {
	Name   string
	Code   string
	Qty    int32
	Email  string
	Region string
	Score  *int32
	Extra  int32
	Amount *jt.BigDecimal
	Token  string
	Child  *Child
}

type Item struct{ Name string }

type Pair struct {
	A int32
	B int32
}

type Nums struct {
	F   float32
	D   float64
	Dec *jt.BigDecimal
	Big *big.Int
	Ch  uint16
	Raw []int8
}

type Ordered struct {
	Alpha    string
	Zeta     string
	Original string
	Secret   string
	Extra    *jt.Map
}

type Node struct {
	Name string
	Self *Node
}

type When struct {
	Day     *jt.LocalDate
	Moment  *jt.LocalDateTime
	Stamped *jt.LocalDate
	Legacy  *jt.Date
}

type PointRec struct {
	X     int32
	Y     int32
	Label string
}

type Poly struct{ Label string }
type Circle struct {
	Poly
	Radius float64
}
type Square struct {
	Poly
	Side float64
}

type Bag struct {
	Name string
	Rest *jt.Map
}

// dec parses a BigDecimal the way the JDK binding holds one.
func dec(s string) *jt.BigDecimal {
	d, ok := json.ParseDecimal(s)
	if !ok {
		panic("bad decimal " + s)
	}
	return &jt.BigDecimal{Decimal: d}
}

func bigInt(s string) *big.Int {
	n := new(big.Int)
	if _, ok := n.SetString(s, 10); !ok {
		panic("bad int " + s)
	}
	return n
}
