// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package gen

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/internal/translate"
	"github.com/marcelocantos/jago/rt/java"
	rtjson "github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// TestWebGlueInstanceOfDoesNotCallGetSuperclass: the emitted Matches
// calls the pack. Class.getSuperclass of a JDK class with no facts
// panics, and that panic used to escape the handler list.
func TestWebGlueInstanceOfDoesNotCallGetSuperclass(t *testing.T) {
	if !strings.Contains(webSupport, "web.ExceptionInstanceOf") {
		t.Fatal("the web glue does not call web.ExceptionInstanceOf")
	}
	if strings.Contains(webSupport, "GetSuperclass") {
		t.Fatal("the web glue calls Class.getSuperclass")
	}
	if strings.Contains(webSupport, `"reflect"`) {
		t.Fatal("the web glue still imports reflect for the class chain")
	}
}

// anyGetterBean is the Go value the synthesised accessors read.
type anyGetterBean struct {
	Message string
	Extra   [][2]string
}

// TestAnyGetterBeanIsEmittedAndWritten: a translated application class
// with one @JsonProperty and one @JsonAnyGetter, absent from the JSON
// witness, is emitted as a bean and writes the validation-error object
// recorded from Spring.
func TestAnyGetterBeanIsEmittedAndWritten(t *testing.T) {
	dump := subsetDump(t)
	dump.Types["com.acme.Already"] = &witness.TypeInfo{Raw: "com.acme.Already", Kind: "bean", Java: "`com.acme.Already`"}
	raw, err := json.Marshal(dump)
	if err != nil {
		t.Fatal(err)
	}
	classes := map[string]*appjar.Entry{}
	syms := &translate.Symbols{Classes: map[string]translate.ClassSymbol{}, Methods: map[string]translate.MethodSymbol{}}
	add := func(internal string, cf *classfile.Class, methods map[string]string) {
		classes[internal] = &appjar.Entry{Class: cf, Origin: appjar.OriginApp}
		syms.Classes[internal] = translate.ClassSymbol{GoType: "*" + cf.Name[strings.LastIndex(cf.Name, "/")+1:]}
		for name, result := range methods {
			desc := "()Ljava/lang/String;"
			if name == "getAdditionalProperties" {
				desc = "()Ljava/util/Map;"
			}
			if name == "getMissing" {
				desc = "()Lcom/acme/Missing;"
			}
			syms.Methods[internal+"."+name+desc] = translate.MethodSymbol{GoName: name, Result: result}
		}
	}
	add("com/acme/ValidationMessage", validationClass(), map[string]string{
		"getMessage": "string", "getAdditionalProperties": "java.Map",
	})
	add("com/acme/Sorted", sortedClass(), map[string]string{
		"getApple": "string", "getZebra": "string", "getAdditionalProperties": "java.Map",
	})
	add("com/acme/Formatted", formattedClass(), map[string]string{
		"getMessage": "string", "getAdditionalProperties": "java.Map",
	})
	add("com/acme/Already", validationClass(), map[string]string{
		"getMessage": "string", "getAdditionalProperties": "java.Map",
	})
	add("com/acme/UnknownProp", unknownClass(), map[string]string{
		"getMissing": "java.Map", "getAdditionalProperties": "java.Map",
	})
	add("com/acme/Erased", erasedClass(), map[string]string{
		"getMessage": "string", "getAdditionalProperties": "java.Map",
	})

	e := &emitter{a: &EmitArgs{Ix: &spring.Index{App: &appjar.App{Classes: classes}}, JSON: raw}, sym: syms}
	extras := e.anyGetterExtras()
	if _, ok := extras["com.acme.ValidationMessage"]; !ok {
		t.Fatalf("ValidationMessage was not synthesised: %v", keysOf(extras))
	}
	if _, ok := extras["com.acme.Sorted"]; !ok {
		t.Fatalf("Sorted was not synthesised: %v", keysOf(extras))
	}
	for _, skip := range []string{"com.acme.Formatted", "com.acme.Already", "com.acme.UnknownProp", "com.acme.Erased"} {
		if _, ok := extras[skip]; ok {
			t.Errorf("%s was synthesised", skip)
		}
	}
	info := extras["com.acme.ValidationMessage"]
	if info.Serializer != beanSerializer || info.Ser == nil || info.Ser.AnyGetter {
		t.Fatalf("serializer %+v", info)
	}
	if info.Ser.Shape == nil || *info.Ser.Shape != "ANY" {
		t.Fatalf("shape %v", info.Ser.Shape)
	}
	props := info.Ser.Properties
	if len(props) != 2 || props[0].Name != "message" || props[0].Writer != beanWriter || props[1].Name != "additionalProperties" || props[1].Writer != anyWriter {
		t.Fatalf("properties %+v", props)
	}
	if props[0].Suppress != "none" || props[0].SuppressNulls || props[0].Serializer == nil || *props[0].Serializer != dump.Types["java.lang.String"].Serializer {
		t.Fatalf("message property %+v", props[0])
	}
	if props[1].Serializer != nil || props[1].Suppress != "none" {
		t.Fatalf("any-getter property %+v", props[1])
	}
	var names []string
	for _, p := range extras["com.acme.Sorted"].Ser.Properties {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "apple,zebra,additionalProperties" {
		t.Fatalf("properties %s", strings.Join(names, ","))
	}
	jb := e.a.JSONBeans["com.acme.ValidationMessage"]
	if jb == nil || jb.Getters["method:getMessage"].Name != "getMessage" || jb.Getters["method:getAdditionalProperties"].Name != "getAdditionalProperties" {
		t.Fatalf("accessors %+v", jb)
	}

	src := e.json()
	if len(e.errs) > 0 {
		t.Fatal(e.errs)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "jago_json.go", src, 0); err != nil {
		t.Fatalf("jago_json.go does not parse: %v\n%s", err, src)
	}
	// The extra types are a quoted Go string, so their JSON quotes are escaped.
	for _, want := range []string{`"method:getMessage"`, `"method:getAdditionalProperties"`, beanSerializer, anyWriter, `\"suppress\":\"none\"`, "jagoExtraJSON"} {
		if !strings.Contains(src, want) {
			t.Errorf("jago_json.go lacks %s", want)
		}
	}
	if strings.Contains(src, "com.acme.Formatted") || strings.Contains(src, "com.acme.Erased") {
		t.Errorf("a skipped class was emitted:\n%s", src)
	}

	blob, err := json.Marshal(extras)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]*witness.TypeInfo
	if err := json.Unmarshal(blob, &decoded); err != nil {
		t.Fatal(err)
	}
	for k, ti := range decoded {
		dump.Types[k] = ti
	}
	bean := &anyGetterBean{
		Message: "Field 'firstName' must not be null (rejected value: null)",
		Extra:   [][2]string{{"field", "firstName"}, {"rejectedValue", "null"}, {"defaultMessage", "must not be null"}},
	}
	acc := &witness.Accessors{Beans: map[string]*witness.BeanAccessors{
		"com.acme.ValidationMessage": {
			GoType: reflect.TypeOf(bean),
			Getters: map[string]func(any) any{
				"method:getMessage": func(o any) any { return o.(*anyGetterBean).Message },
				"method:getAdditionalProperties": func(o any) any {
					m := java.NewLinkedHashMap()
					for _, kv := range o.(*anyGetterBean).Extra {
						m.Put(kv[0], kv[1])
					}
					return m
				},
			},
		},
	}}
	built, err := witness.Build(dump, webjava.JDK(), acc)
	if err != nil {
		t.Fatal(err)
	}
	mapper, err := rtjson.NewMapper(built.Config)
	if err != nil {
		t.Fatal(err)
	}
	out, err := mapper.Write(built.Type("com.acme.ValidationMessage"), bean)
	if err != nil {
		t.Fatal(err)
	}
	var got any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, pilotErrorObject(t)) {
		raw, _ := json.Marshal(pilotErrorObject(t))
		t.Fatalf("error object\n got %s\nwant %s", out, raw)
	}
}

func keysOf(m map[string]*witness.TypeInfo) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func subsetDump(t *testing.T) *witness.Dump {
	t.Helper()
	d, err := witness.Load("../../rt/json/testdata/fixtures/boot-4.0/gen/witness-json.json")
	if err != nil {
		t.Fatal(err)
	}
	out := &witness.Dump{Format: d.Format, Jackson: d.Jackson, Mapper: d.Mapper, Types: map[string]*witness.TypeInfo{}}
	for _, k := range []string{"java.lang.String", "java.lang.Object", "java.util.Map<java.lang.String,java.lang.Object>"} {
		if d.Types[k] == nil {
			t.Fatalf("fixture lacks %s", k)
		}
		out.Types[k] = d.Types[k]
	}
	return out
}

func pilotErrorObject(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile("../../rt/web/testdata/fixtures/boot-4.2/pilot/pilot.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Exchanges []struct {
			Response struct {
				Status int    `json:"status"`
				Body   string `json:"body"`
			} `json:"response"`
		} `json:"exchanges"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for _, ex := range file.Exchanges {
		if ex.Response.Status != 400 {
			continue
		}
		var body map[string]any
		if json.Unmarshal([]byte(ex.Response.Body), &body) != nil {
			continue
		}
		errs, _ := body["schemaValidationErrors"].([]any)
		if len(errs) != 1 {
			continue
		}
		one, _ := errs[0].(map[string]any)
		if one["message"] != "Field 'firstName' must not be null (rejected value: null)" {
			continue
		}
		return one
	}
	t.Fatal("the pilot fixture has no single firstName validation error")
	return nil
}

func jann(simple string, elems ...classfile.Element) *classfile.Annotation {
	return &classfile.Annotation{Type: "Lcom/fasterxml/jackson/annotation/" + simple + ";", Elements: elems}
}

func jann3(simple string, elems ...classfile.Element) *classfile.Annotation {
	return &classfile.Annotation{Type: "Ltools/jackson/annotation/" + simple + ";", Elements: elems}
}

func jstr(name, v string) classfile.Element {
	return classfile.Element{Name: name, Value: classfile.ElementValue{Tag: 's', Const: v}}
}

func noArg(name, desc, sig string, anns ...*classfile.Annotation) *classfile.Member {
	return &classfile.Member{Access: classfile.AccPublic, Name: name, Descriptor: desc, Signature: sig, Annotations: anns}
}

func validationClass() *classfile.Class {
	return &classfile.Class{
		Name:        "com/acme/ValidationMessage",
		Annotations: []*classfile.Annotation{jann("JsonTypeName", jstr("value", "ValidationMessage"))},
		Methods: []*classfile.Member{
			noArg("getMessage", "()Ljava/lang/String;", "", jann("JsonProperty", jstr("value", "message"))),
			noArg("getSecret", "()Ljava/lang/String;", "", jann("JsonIgnore")),
			{Access: classfile.AccPublic, Name: "getAdditionalProperty", Descriptor: "(Ljava/lang/String;)Ljava/lang/Object;"},
			noArg("getAdditionalProperties", "()Ljava/util/Map;", "()Ljava/util/Map<Ljava/lang/String;Ljava/lang/Object;>;", jann3("JsonAnyGetter")),
		},
	}
}

func sortedClass() *classfile.Class {
	return &classfile.Class{
		Name: "com/acme/Sorted",
		Methods: []*classfile.Member{
			noArg("getZebra", "()Ljava/lang/String;", ""),
			noArg("getApple", "()Ljava/lang/String;", ""),
			noArg("getAdditionalProperties", "()Ljava/util/Map;", "()Ljava/util/Map<Ljava/lang/String;Ljava/lang/Object;>;", jann("JsonAnyGetter")),
		},
	}
}

func formattedClass() *classfile.Class {
	return &classfile.Class{
		Name: "com/acme/Formatted",
		Methods: []*classfile.Member{
			noArg("getMessage", "()Ljava/lang/String;", "", jann("JsonProperty", jstr("value", "message")), jann("JsonFormat")),
			noArg("getAdditionalProperties", "()Ljava/util/Map;", "()Ljava/util/Map<Ljava/lang/String;Ljava/lang/Object;>;", jann("JsonAnyGetter")),
		},
	}
}

func unknownClass() *classfile.Class {
	return &classfile.Class{
		Name: "com/acme/UnknownProp",
		Methods: []*classfile.Member{
			noArg("getMissing", "()Lcom/acme/Missing;", ""),
			noArg("getAdditionalProperties", "()Ljava/util/Map;", "()Ljava/util/Map<Ljava/lang/String;Ljava/lang/Object;>;", jann("JsonAnyGetter")),
		},
	}
}

func erasedClass() *classfile.Class {
	return &classfile.Class{
		Name: "com/acme/Erased",
		Methods: []*classfile.Member{
			noArg("getMessage", "()Ljava/lang/String;", ""),
			noArg("getAdditionalProperties", "()Ljava/util/Map;", "", jann("JsonAnyGetter")),
		},
	}
}
