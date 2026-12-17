// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/packs"
)

// TestEnumConstructorBytecodeKey is the FACT Action shape. javac's tree
// gives the constructor the source descriptor (String)V. The class file,
// and the closure, name the same constructor with the hidden enum name
// and ordinal prepended. Requesting only the class-file methods must
// still translate that constructor: leaving it as an outside-closure
// stub taints <clinit>, and every caller of <clinit>, with no diagnostic.
func TestEnumConstructorBytecodeKey(t *testing.T) {
	if _, err := jdk.Home(); err != nil {
		t.Skipf("needs a JDK: %v", err)
	}
	const className = "cases/enumctor/Action"
	work := t.TempDir()
	src := filepath.Join(work, "src")
	pkgDir := filepath.Join(src, "cases", "enumctor")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `package cases.enumctor;
import java.util.Arrays;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
public enum Action {
    NEAREST("nearest"), UNDEFINED("undefined");
    public final String name;
    private static final Map<String, Action> LOOKUP = new ConcurrentHashMap<>();
    static {
        Arrays.stream(values()).forEach(a -> LOOKUP.put(a.name.toLowerCase(Locale.getDefault()), a));
    }
    Action(String name) { this.name = name; }
    public static Action find(String name) {
        String key = name.toLowerCase(Locale.getDefault());
        if (!LOOKUP.containsKey(key)) throw new IllegalArgumentException(name);
        return LOOKUP.get(key);
    }
}
`
	if err := os.WriteFile(filepath.Join(pkgDir, "Action.java"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	trees := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{SourceRoots: []string{src}, OutDir: trees, WorkDir: filepath.Join(work, "javac"), Release: fmt.Sprint(baseRelease)})
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Unresolved) > 0 {
		t.Fatalf("javac left expressions unresolved: %v", sum.Unresolved)
	}
	units, err := frontend.Load(trees)
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(filepath.Join(work, "javac", "classes"), nil)
	if err != nil {
		t.Fatal(err)
	}
	entry := app.Classes[className]
	if entry == nil || entry.Class == nil {
		t.Fatalf("class file %s was not loaded", className)
	}
	var methods []string
	var bytecodeCtor string
	for _, md := range entry.Class.Methods {
		methods = append(methods, className+"."+md.Name+md.Descriptor)
		if md.Name == "<init>" {
			bytecodeCtor = md.Descriptor
		}
	}
	if bytecodeCtor == "" || bytecodeCtor == "(Ljava/lang/String;)V" || !strings.HasPrefix(bytecodeCtor, "(Ljava/lang/String;I") {
		t.Fatalf("class-file constructor is %q; javac should prepend the hidden name and ordinal", bytecodeCtor)
	}
	mdl := model.Build(app, units)
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	res, err := Translate(&Args{
		Model: mdl, Packs: pm, Module: "example.com/enumctor", Package: "app",
		Classes: []string{className}, Methods: methods,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.NotEmitted) != 0 || len(res.Tainted) != 0 {
		t.Fatalf("enum constructor %s requested as %s was treated as outside the closure\nNotEmitted: %v\nTainted: %v\nDiagnostics: %v",
			"(Ljava/lang/String;)V", bytecodeCtor, res.NotEmitted, res.Tainted, res.Diagnostics)
	}
	var srcGo string
	for _, b := range res.Files {
		srcGo += string(b)
	}
	if strings.Contains(srcGo, "outside the converted closure") {
		t.Fatal("generated Go stubs a method as outside the converted closure")
	}
	if !strings.Contains(srcGo, `"nearest"`) {
		t.Fatal("generated Go does not construct the NEAREST constant")
	}
}
