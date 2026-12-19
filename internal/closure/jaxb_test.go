// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package closure

import (
	"archive/zip"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/spring"
	"github.com/marcelocantos/jago/packs"
)

// JAXB annotations on a type Jackson writes. Spring PetClinic REST's own
// mapper (recorded from the application in
// rt/jdbc/testdata/t29record/recorded.json) ignores a bare @XmlElement:
// no Jackson JAXB module is on its class path. The model therefore
// covers only that: a bare @XmlElement. An explicit element, another
// JAXB annotation, or a Jackson JAXB module on the class path changes
// the document Jackson writes, and an operation that meets one stays on
// Java. Each case is a javac fixture run through the closure.

const jaxbLibraryAnnotation = `package jakarta.xml.bind.annotation;
import java.lang.annotation.*;
@Retention(RetentionPolicy.RUNTIME)
public @interface %s { String name() default "##default"; boolean required() default false; }`

const jaxbModuleStub = `package tools.jackson.module.jakarta.xmlbind;
public class JakartaXmlBindAnnotationModule {}`

const jaxbApp = `package sample;
import jakarta.xml.bind.annotation.*;
public class Api {
    public static class Vet {
        private String name = "x";
        %s
        public String getName() { return name; }
    }
    public Vet vet() { return new Vet(); }
}`

type jaxbCase struct {
	name      string
	annotate  string
	withMod   bool
	closes    bool
	blockerIn string // a substring of a blocker name, when it does not close
	// without removes types from a copy of the model.
	without []string
}

func TestJAXBClosureFollowsTheRecordedMapper(t *testing.T) {
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := packs.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	cases := []jaxbCase{
		{name: "bare XmlElement closes", annotate: "@XmlElement", closes: true},
		{name: "XmlElement with a name", annotate: `@XmlElement(name = "specialtyList")`, blockerIn: "jakarta/xml/bind/annotation/XmlElement"},
		{name: "XmlElement with required", annotate: `@XmlElement(required = true)`, blockerIn: "jakarta/xml/bind/annotation/XmlElement"},
		{name: "XmlElementWrapper", annotate: `@XmlElementWrapper(name = "w")`, blockerIn: "jakarta/xml/bind/annotation/XmlElementWrapper"},
		{name: "Jackson JAXB module on the class path", annotate: "@XmlElement", withMod: true, blockerIn: "JakartaXmlBindAnnotationModule"},
		// Seeded: the same fixture against a model that lacks the type
		// the pack lists must stop closing.
		{name: "model without XmlElement", annotate: "@XmlElement", blockerIn: "jakarta/xml/bind/annotation/XmlElement", without: []string{"jakarta/xml/bind/annotation/XmlElement"}},
	}
	op := spring.Operation{Name: "GET /vet", Kind: "http", Class: "sample/Api", Method: "vet()Lsample/Api$Vet;"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			lib := filepath.Join(dir, "lib")
			app := filepath.Join(dir, "app")
			write := func(path, body string) string {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
				return path
			}
			sources := []string{
				write(filepath.Join(dir, "src/jakarta/xml/bind/annotation/XmlElement.java"), strings.Replace(jaxbLibraryAnnotation, "%s", "XmlElement", 1)),
				write(filepath.Join(dir, "src/jakarta/xml/bind/annotation/XmlElementWrapper.java"), strings.Replace(jaxbLibraryAnnotation, "%s", "XmlElementWrapper", 1)),
				write(filepath.Join(dir, "src/tools/jackson/module/jakarta/xmlbind/JakartaXmlBindAnnotationModule.java"), jaxbModuleStub),
			}
			compile := func(out string, extra string, srcs ...string) {
				t.Helper()
				args := []string{"-proc:none", "-g:none", "-d", out}
				if extra != "" {
					args = append(args, "-cp", extra)
				}
				cmd := child.Command(javac, append(args, srcs...)...)
				if o, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("javac: %v\n%s", err, o)
				}
			}
			if err := os.MkdirAll(lib, 0o755); err != nil {
				t.Fatal(err)
			}
			compile(lib, "", sources...)
			// Each library class goes in its own jar entry; the module
			// class is left out unless the case puts it on the path.
			jar := filepath.Join(dir, "jaxb.jar")
			zf, err := os.Create(jar)
			if err != nil {
				t.Fatal(err)
			}
			zw := zip.NewWriter(zf)
			err = filepath.WalkDir(lib, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				rel, _ := filepath.Rel(lib, p)
				if strings.Contains(rel, "xmlbind") && !tc.withMod {
					return nil
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				w, err := zw.Create(filepath.ToSlash(rel))
				if err != nil {
					return err
				}
				_, err = w.Write(data)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			zf.Close()
			if err := os.MkdirAll(app, 0o755); err != nil {
				t.Fatal(err)
			}
			compile(app, lib, write(filepath.Join(dir, "src/sample/Api.java"), strings.Replace(jaxbApp, "%s", tc.annotate, 1)))
			loaded, err := appjar.Load(app, []string{jar})
			if err != nil {
				t.Fatal(err)
			}
			m := model
			if len(tc.without) > 0 {
				cp := *model
				cp.Types = maps.Clone(model.Types)
				for _, n := range tc.without {
					delete(cp.Types, n)
				}
				m = &cp
			}
			got := New(loaded, catalog, m).Analyze(op)
			if got.Closes != tc.closes {
				t.Fatalf("closes = %v, want %v; blockers %+v", got.Closes, tc.closes, got.Blockers)
			}
			if tc.closes {
				return
			}
			found := false
			for _, b := range got.Blockers {
				if strings.Contains(b.Name, tc.blockerIn) {
					found = true
				}
			}
			if !found {
				t.Fatalf("no blocker names %q: %+v", tc.blockerIn, got.Blockers)
			}
		})
	}
}

// The model's rule is the recording's: the application's own mapper
// registered none of the modules the model refuses with, and wrote the
// JavaBean names for a Vet whose getters carry bare @XmlElement.
func TestJAXBModelMatchesTheRecording(t *testing.T) {
	data, err := os.ReadFile("../../rt/jdbc/testdata/t29record/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Jackson struct {
			Modules               []string `json:"modules"`
			VetJSON               string   `json:"vetJson"`
			JAXBModuleOnClassPath bool     `json:"jaxbModuleOnClassPath"`
		} `json:"jackson"`
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	model, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	mt := model.Types["jakarta/xml/bind/annotation/XmlElement"]
	if !mt.BareAnnotation || len(mt.RefusedWith) == 0 {
		t.Fatalf("the model does not limit XmlElement to a bare use without a JAXB module: %+v", mt)
	}
	if rec.Jackson.JAXBModuleOnClassPath {
		t.Fatal("the recorded class path had a Jackson JAXB module; the model's rule is for one without")
	}
	for _, m := range rec.Jackson.Modules {
		for _, r := range mt.RefusedWith {
			if strings.ReplaceAll(m, ".", "/") == r {
				t.Fatalf("the recorded mapper registered %s, which the model refuses", m)
			}
		}
	}
	var vet map[string]any
	if err := json.Unmarshal([]byte(rec.Jackson.VetJSON), &vet); err != nil {
		t.Fatal(err)
	}
	var names []string
	for k := range vet {
		names = append(names, k)
	}
	sort.Strings(names)
	if got, want := strings.Join(names, ","), "firstName,id,lastName,specialties"; got != want {
		t.Fatalf("recorded Vet properties %s, want the JavaBean names %s", got, want)
	}
}
