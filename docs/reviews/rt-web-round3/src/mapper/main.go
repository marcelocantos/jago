//go:build jagoreview

// Print the live witness refusal and the original mapper error for each input.
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"reflect"

	rt "github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

type sample struct{ ID, Type, Input string }
type Bag struct{ Label string }
type Flat struct{ Detail *Part }
type Part struct{ Title string }
type Medium struct{}
type Print struct{ Edition string }
type Code struct{ Value string }
type Viewed struct{ Caption, Detail string }

func main() {
	if len(os.Args) != 2 {
		panic("expected witness file")
	}
	d, err := witness.Load(os.Args[1])
	if err != nil {
		panic(err)
	}
	access := &witness.Accessors{Beans: map[string]*witness.BeanAccessors{}}
	for _, value := range []any{Bag{}, Flat{}, Part{}, Medium{}, Print{}, Code{}, Viewed{}} {
		typ := reflect.TypeOf(value)
		class := typ.Name()
		access.Beans["review3.Shapes$"+class] = &witness.BeanAccessors{
			GoType: reflect.PointerTo(typ), New: func() any { return reflect.New(typ).Interface() },
		}
	}
	b, err := witness.Build(d, webjava.JDK(), access)
	if err != nil {
		panic(err)
	}
	m, err := rt.NewMapper(b.Config)
	if err != nil {
		panic(err)
	}
	var rows []sample
	if err := json.NewDecoder(os.Stdin).Decode(&rows); err != nil {
		panic(err)
	}
	out := []map[string]any{}
	for _, s := range rows {
		t := b.Type(s.Type)
		result := map[string]any{"id": s.ID, "type": s.Type}
		if t.Unreadable != nil {
			result["readRefusal"] = t.Unreadable.Error()
		}
		if t.Unwritable != nil {
			result["writeRefusal"] = t.Unwritable.Error()
		}
		data, err := base64.StdEncoding.DecodeString(s.Input)
		if err != nil {
			panic(err)
		}
		_, err = m.Read(t, data)
		if e, ok := err.(*rt.Error); ok {
			result["class"], result["message"], result["original"] = e.Class, e.Error(), e.Original
			result["definition"] = e.Definition()
		} else if err != nil {
			result["error"] = err.Error()
		}
		out = append(out, result)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(fmt.Sprint(err))
	}
}
