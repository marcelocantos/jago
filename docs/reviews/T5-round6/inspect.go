//go:build ignore

// Inspect the model built from an already-exported tree directory.
// The ignore tag keeps go test from building this review tool.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: inspect <app.jar> <trees-dir> <out-dir>")
		os.Exit(2)
	}
	app, err := appjar.Load(os.Args[1], nil)
	if err != nil {
		panic(err)
	}
	units, err := frontend.Load(os.Args[2])
	if err != nil {
		panic(err)
	}
	m := model.Build(app, units)
	var withSource, methods, withTree, implicit, bytecode int
	for _, name := range m.Names {
		c := m.Classes[name]
		if c.Tree != nil {
			withSource++
		}
		for _, meth := range c.Methods {
			methods++
			switch {
			case meth.Tree != nil:
				withTree++
			case meth.Implicit:
				implicit++
			default:
				bytecode++
			}
		}
	}
	checked, missing := m.CrossCheck()
	out := os.Args[3]
	if err := os.MkdirAll(out, 0o755); err != nil {
		panic(err)
	}
	rep := fmt.Sprintf("classes=%d with_source=%d without_source=%d\nmethods=%d with_tree=%d compiler_generated=%d bytecode_only=%d\ncross_checked=%d missing=%d diagnostics=%d errors=%d\n",
		len(m.Names), withSource, len(m.Names)-withSource, methods, withTree, implicit, bytecode, checked, len(missing), len(m.Diagnostics), m.Errors())
	fmt.Print(rep)
	write(out+"/summary.txt", rep)

	var nosrc strings.Builder
	for _, name := range m.Names {
		c := m.Classes[name]
		if c.Tree != nil {
			continue
		}
		d := c.Decl
		fmt.Fprintf(&nosrc, "%s access=%s source=%q super=%s record=%v methods=%d\n",
			name, flags(d.Access), d.SourceFile, d.Super, d.Record, len(d.Methods))
		for _, ic := range d.InnerClasses {
			if ic.Inner == name {
				fmt.Fprintf(&nosrc, "  inner outer=%s name=%q access=%s\n", ic.Outer, ic.Name, flags(ic.Access))
			}
		}
		for _, meth := range c.Methods {
			fmt.Fprintf(&nosrc, "  method %s%s access=%s implicit=%v tree=%v\n",
				meth.Decl.Name, meth.Decl.Descriptor, flags(meth.Decl.Access), meth.Implicit, meth.Tree != nil)
		}
	}
	write(out+"/no-source.txt", nosrc.String())

	var imp strings.Builder
	fmt.Fprintf(&imp, "class\tname\tdesc\taccess\tcategory\tsource\thas_code\n")
	for _, name := range m.Names {
		c := m.Classes[name]
		for _, meth := range c.Methods {
			if !meth.Implicit {
				continue
			}
			has := meth.Decl.Code != nil
			fmt.Fprintf(&imp, "%s\t%s\t%s\t%s\t%s\t%s\t%v\n",
				name, meth.Decl.Name, meth.Decl.Descriptor, flags(meth.Decl.Access),
				category(c, meth), c.File, has)
		}
	}
	write(out+"/implicit.tsv", imp.String())

	var diag strings.Builder
	for _, d := range m.Diagnostics {
		fmt.Fprintf(&diag, "%s\t%s\t%d\t%s\t%s\n", d.Severity, d.File, d.Line, d.Class, d.Message)
	}
	write(out+"/diagnostics.tsv", diag.String())
	var miss strings.Builder
	for _, s := range missing {
		miss.WriteString(s)
		miss.WriteByte('\n')
	}
	write(out+"/missing.txt", miss.String())
}

func write(path, s string) {
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		panic(err)
	}
}

func flags(a uint16) string {
	var parts []string
	add := func(bit uint16, name string) {
		if a&bit != 0 {
			parts = append(parts, name)
		}
	}
	add(classfile.AccPublic, "public")
	add(classfile.AccPrivate, "private")
	add(classfile.AccProtected, "protected")
	add(classfile.AccStatic, "static")
	add(classfile.AccFinal, "final")
	add(classfile.AccBridge, "bridge")
	add(classfile.AccInterface, "interface")
	add(classfile.AccAbstract, "abstract")
	add(classfile.AccSynthetic, "synthetic")
	add(classfile.AccAnnotation, "annotation")
	add(classfile.AccEnum, "enum")
	add(classfile.AccModule, "module")
	if len(parts) == 0 {
		return fmt.Sprintf("0x%04x", a)
	}
	return strings.Join(parts, ",") + fmt.Sprintf(" 0x%04x", a)
}

func category(c *model.Class, meth *model.Method) string {
	d := meth.Decl
	if d.Access&classfile.AccBridge != 0 {
		return "bridge"
	}
	if strings.HasPrefix(d.Name, "lambda$") {
		return "lambda"
	}
	if strings.HasPrefix(d.Name, "access$") {
		return "accessor"
	}
	if d.Name == "<clinit>" {
		return "clinit"
	}
	if c.Decl.Access&classfile.AccEnum != 0 && (d.Name == "values" || d.Name == "valueOf" || d.Name == "$values") {
		return "enum-" + d.Name
	}
	if c.Decl.Record {
		switch d.Name + d.Descriptor {
		case "equals(Ljava/lang/Object;)Z":
			return "record-equals"
		case "hashCode()I":
			return "record-hashCode"
		case "toString()Ljava/lang/String;":
			return "record-toString"
		}
		if d.Name == "<init>" {
			return "record-canonical-ctor"
		}
		for _, f := range c.Decl.Fields {
			if f.Access&classfile.AccStatic == 0 && d.Name == f.Name && d.Descriptor == "()"+f.Descriptor {
				return "record-accessor"
			}
		}
	}
	if d.Access&classfile.AccSynthetic != 0 {
		return "synthetic-other"
	}
	return "other"
}
