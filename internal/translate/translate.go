// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package translate is jago's faithful translator: it turns the Java
// method bodies of an application, as javac attributed them, into Go
// with Java semantics on the rt/java runtime. The encoding is
// docs/design/encoding.md; README.md in this directory lists what is
// supported and what is diagnosed.
package translate

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/packs"
)

// Args are the inputs of Translate.
type Args struct {
	// Model is the application: class files joined with javac's trees.
	Model *model.Model
	// Packs are the pack model entries: every reference from
	// application code to a JDK or framework member is translated
	// through one, or diagnosed.
	Packs *packs.Model
	// Module is the Go module path of the output. The runtime is
	// imported as Module + "/rt/java" and a pack as Module + "/" + its
	// model file's import path.
	Module string
	// Package is the name of the generated package; "app" when empty.
	Package string
	// Classes are the internal names of the classes to emit. A local
	// or anonymous class is emitted with the method that declares it
	// and need not be listed.
	Classes []string
	// Methods are the methods and constructors to translate, as
	// "owner.name+descriptor" ("com/acme/Svc.find(I)Lcom/acme/Dto;",
	// "com/acme/Svc.<init>()V"). Nil means every method of every class
	// in Classes. A method of an emitted class that is not listed is
	// emitted as a stub that panics.
	Methods []string
	// Advised are the methods Spring advises through a proxy
	// (transactional, secured, cached), in the form of Methods. A call
	// to one through any receiver but `this` is emitted as a call to
	// m__proxy, which the generators write. An advised method takes
	// the thread token.
	Advised []string
	// RuntimeDir is the root of a Go module laid out as the output is
	// (rt/java, rt/jdbc, ...): the source the emitted package is
	// type-checked against. Empty means this repository's checkout when
	// the translator was built from one, and otherwise the emitted
	// package is only parsed.
	RuntimeDir string
	// RuntimeOverlay maps an import path under Module ("rt/fakepack") to
	// the directory of a package that is not under RuntimeDir.
	RuntimeOverlay map[string]string
	// Cover makes each translated method record its first execution
	// (java.CoverMethod), for the JDK generators' coverage check: a
	// model member counts as exercised when a method whose body resolved
	// it (Result.Uses) ran. Never set for a service.
	Cover bool
}

// Result is what Translate produced.
type Result struct {
	// Files maps a file name in the generated package to its source.
	Files map[string][]byte
	// Diagnostics are the constructs the translator could not encode,
	// sorted by file, line and message.
	Diagnostics []Diagnostic
	// NotEmitted are the requested methods that have no translation
	// because of a diagnostic: each is emitted as a stub that panics
	// with *java.NotTranslated. Sorted.
	NotEmitted []string
	// Tainted are the requested methods that were translated but can
	// reach a method in NotEmitted (or one outside the request). An
	// operation whose closure contains any NotEmitted or Tainted
	// method stays on Java. Sorted.
	Tainted []string
	// Symbols says how the generators find what was emitted.
	Symbols *Symbols
	// Uses lists, for each translated method ("owner.name+descriptor"),
	// the model entries its body resolved, as "type.member" with the
	// type's internal name and the entry's key, sorted. The JDK
	// generators' coverage check reads it.
	Uses map[string][]string
}

// Diagnostic is one construct the translator could not encode.
type Diagnostic struct {
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Class  string `json:"class,omitempty"`
	Method string `json:"method,omitempty"` // "owner.name+descriptor", "" outside a method
	// Kind groups diagnostics for counting: "unmodelled-member",
	// "unmodelled-type", "unsupported-construct", ...
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

func (d Diagnostic) String() string {
	loc := d.File
	if loc == "" {
		loc = d.Class
	}
	return fmt.Sprintf("%s:%d: %s: %s", loc, d.Line, d.Kind, d.Message)
}

// Symbols maps Java names to the Go names of what was emitted.
type Symbols struct {
	// Classes is keyed by internal class name.
	Classes map[string]ClassSymbol
	// Methods is keyed by "owner.name+descriptor".
	Methods map[string]MethodSymbol
}

// ClassSymbol describes one emitted class.
type ClassSymbol struct {
	GoType    string // "*Owner" for a class, "Owner" for an interface
	File      string
	Interface bool
	// Shell is set for a class that was not requested and is emitted
	// only because a requested class's declarations mention its type:
	// every method is a stub.
	Shell bool
	// Embed is the Go type the struct embeds at its root: the Go name of
	// the superclass struct, or "java.Object" (or a pack's struct for a
	// class that extends one). Empty for an interface.
	Embed string
	// Fields are the class's declared fields: the instance fields in
	// declaration order (the struct's own fields, not the embedded
	// ones), then the static fields in declaration order. This is the
	// translator's account of the names it chose, which a generator reads
	// instead of parsing the emitted Go.
	Fields []FieldSymbol
}

// FieldSymbol describes one field of a translated class.
type FieldSymbol struct {
	// Name is the Java field name.
	Name string
	// GoName is the struct field of an instance field, or the package
	// variable of a static one (Owner_name).
	GoName string
	// GoType is the Go type of the field (java.NullString is its null
	// when GoType is "string").
	GoType string
	// Descriptor is the field's erased Java type in descriptor form.
	Descriptor string
	// Static is set for a static field. Its value is read through Ref
	// when the class has a static initialiser, which makes the read run
	// it.
	Static bool
	// Ref is the Go function that returns a pointer to a static field
	// after running the class's static initialiser; empty when the class
	// has none (then GoName is read directly) and for an instance field.
	Ref string
	// Final is set for a final field.
	Final bool
}

// MethodSymbol describes one emitted method or constructor.
type MethodSymbol struct {
	// GoName is the Go method name (instance method), the package
	// function (static method), or the New_ function (constructor).
	GoName string
	Static bool
	// Thread is set when the first parameter is the thread token.
	Thread bool
	// Params and Result are the Go types of the Java parameters and
	// the result ("" for void).
	Params []string
	Result string
	// Stub is set when the body is a panicking stub.
	Stub bool
}

// Translate emits Go for the requested classes and methods. It
// returns an error only for malformed arguments; whatever it cannot
// translate is in Result.Diagnostics.
//
// What it emits is checked: the Go of every method is parsed, and
// type-checked against the runtime's source when that is available
// (Args.RuntimeDir). A method whose Go does not parse or does not
// type-check is emitted again as a stub, with a diagnostic of kind
// "internal" naming the Java file and the line of that method
// (constructor, static initialiser: the unit is the Java member).
// Go in a class's own declarations that fails (its struct, its
// class object) cannot be stubbed away: that is a diagnostic on the
// class, and the Result then does not compile.
func Translate(args *Args) (*Result, error) {
	if args.Model == nil || args.Packs == nil {
		return nil, fmt.Errorf("translate: Model and Packs are required")
	}
	if args.Module == "" {
		return nil, fmt.Errorf("translate: Module is required")
	}
	forced := map[string]string{}
	const maxRounds = 8
	for round := 0; ; round++ {
		tr := &translator{
			localInit: map[int]*frontend.Node{},
			args:      args,
			m:         args.Model,
			packs:     args.Packs,
			classes:   map[string]*classInfo{},
			pkg:       args.Package,
			imports:   map[string]string{"java": "rt/java"},
			forced:    forced,
			uses:      map[string]map[string]bool{},
		}
		if tr.pkg == "" {
			tr.pkg = "app"
		}
		for q, p := range args.Packs.Imports {
			tr.imports[q] = p
		}
		if err := tr.build(); err != nil {
			return nil, err
		}
		tr.applyForced()
		res := tr.emitAll()
		res.Uses = map[string][]string{}
		for k, set := range tr.uses {
			if len(set) == 0 {
				continue
			}
			var l []string
			for u := range set {
				l = append(l, u)
			}
			sort.Strings(l)
			res.Uses[k] = l
		}
		progress := false
		for _, b := range tr.bad {
			if _, isMethod := tr.methodOf(b.key); isMethod && forced[b.key] == "" {
				forced[b.key] = b.kind + ": " + b.msg
				progress = true
			}
		}
		if len(tr.bad) == 0 {
			return res, nil
		}
		if progress && round < maxRounds {
			continue
		}
		// What is left cannot be isolated to a method.
		for _, b := range tr.bad {
			res.Diagnostics = append(res.Diagnostics, tr.badDiag(b, "could not be isolated to a method: "))
		}
		sortDiagnostics(res.Diagnostics)
		return res, nil
	}
}

type translator struct {
	args    *Args
	m       *model.Model
	packs   *packs.Model
	pkg     string
	imports map[string]string // qualifier -> path under the module

	// localInit is the initialiser of every local variable declared with
	// one, by symbol id: what a `final`-in-effect local can hold.
	localInit map[int]*frontend.Node

	classes map[string]*classInfo // every application class that has a tree
	order   []string              // sorted class names
	emit    map[string]bool       // classes to emit
	shell   map[string]bool       // emitted classes that are declarations only (declareShells)
	want    map[string]bool       // requested method keys; nil = all
	advised map[string]bool

	slots    map[string]*slot // family root + "|" + name + desc
	topNames map[string]bool  // package-level Go names in use

	// lastRef is the model entry the last lookup resolved ("type.key"),
	// for Args.Cover's instrumentation.
	lastRef string

	// methodGoIDs and methodAlt keep two Java methods whose Go names
	// meet apart (nameMembers).
	methodGoIDs, methodAlt map[string]string

	// forced are the methods whose Go failed the check in an earlier
	// round (key to the reason): they are emitted as stubs.
	forced map[string]string
	// bad are the failures of the check of this round.
	bad []badChunk

	diags    []Diagnostic
	failed   map[string]bool // method keys with a stub body
	calls    map[string]map[string]bool
	samCache map[string]*samInfo
	supCache map[string][]string

	// uses are the model entries each translated method resolved
	// (method key to "type.member"); useSink is the current method's.
	uses    map[string]map[string]bool
	useSink map[string]bool
}

// diag records a diagnostic.
// diag records a diagnostic. Every diagnostic names a real line: one
// raised without a node takes the line of its method, or of its class.
func (tr *translator) diag(d Diagnostic) {
	if d.Line == 0 {
		if c := tr.classes[d.Class]; c != nil {
			if c.tree != nil {
				d.Line = c.tree.Line
			}
			for _, m := range c.methods {
				if m.tree != nil && m.key() == d.Method {
					d.Line = m.tree.Line
				}
			}
		}
	}
	tr.diags = append(tr.diags, d)
}

// useImports is a hook for import tracking; imports are resolved from
// the generated source, so it returns its argument.
func (tr *translator) useImports(g string) string { return g }

func methodKey(owner, name, desc string) string { return owner + "." + name + desc }

func (tr *translator) emitAll() *Result {
	res := &Result{Files: map[string][]byte{}, Symbols: &Symbols{Classes: map[string]ClassSymbol{}, Methods: map[string]MethodSymbol{}}}
	// Group emitted classes by top-level class: one file each.
	byTop := map[string][]*classInfo{}
	var tops []string
	for _, name := range tr.order {
		c := tr.classes[name]
		if !tr.emit[name] {
			continue
		}
		top := c.top()
		if _, ok := byTop[top.name]; !ok {
			tops = append(tops, top.name)
		}
		byTop[top.name] = append(byTop[top.name], c)
	}
	sort.Strings(tops)
	markedFiles := map[string][]byte{}
	for _, top := range tops {
		tc := tr.classes[top]
		var body strings.Builder
		for _, c := range byTop[top] {
			body.WriteString(tr.emitClass(c))
			cs := ClassSymbol{GoType: tr.goType(&jtype{k: 'L', name: c.name}), File: tc.fileName(), Interface: c.isInterface, Shell: tr.shell[c.name]}
			cs.Embed, cs.Fields = tr.classFieldSymbols(c)
			res.Symbols.Classes[c.name] = cs
		}
		src, marked := tr.finishFile(tc, body.String())
		res.Files[tc.fileName()] = src
		markedFiles[tc.fileName()] = marked
	}
	if len(tr.bad) == 0 {
		tr.checkTypes(markedFiles)
	}
	// Symbols and the not-emitted sets.
	for _, name := range tr.order {
		c := tr.classes[name]
		if !tr.emit[name] {
			continue
		}
		for _, m := range c.methods {
			if m.synthetic && !m.bridge {
				continue
			}
			key := m.key()
			sym := MethodSymbol{GoName: m.callName(), Static: m.static, Thread: m.thread(), Stub: tr.failed[key] || !tr.wanted(m)}
			if m.isCtor {
				sym.GoName = "New_" + c.goName + m.suffix
			} else if m.static {
				sym.GoName = c.goName + "_" + m.goName
			}
			for _, p := range m.params {
				sym.Params = append(sym.Params, tr.goType(p))
			}
			sym.Result = tr.goType(m.result)
			res.Symbols.Methods[key] = sym
			if tr.failed[key] && tr.wanted(m) {
				res.NotEmitted = append(res.NotEmitted, key)
			}
		}
	}
	sort.Strings(res.NotEmitted)
	res.Tainted = tr.tainted()
	sortDiagnostics(tr.diags)
	// The same construct can be reached twice (a pre-scan and the
	// emission): keep one of each.
	var out []Diagnostic
	for i, d := range tr.diags {
		if i > 0 && d == tr.diags[i-1] {
			continue
		}
		// A shell is a declaration nobody asked to translate: what
		// its own declarations cannot express does not bear on the
		// request.
		if tr.shell[d.Class] {
			continue
		}
		out = append(out, d)
	}
	res.Diagnostics = out
	return res
}

// tainted returns the requested, translated methods from which a stub
// is reachable through calls.
func (tr *translator) tainted() []string {
	bad := map[string]bool{}
	for k := range tr.failed {
		bad[k] = true
	}
	// A call to a slot reaches every implementation in it.
	changed := true
	for changed {
		changed = false
		for caller, callees := range tr.calls {
			if bad[caller] {
				continue
			}
			for callee := range callees {
				if bad[callee] {
					bad[caller] = true
					changed = true
					break
				}
			}
		}
	}
	var out []string
	for k := range bad {
		if !tr.failed[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func (tr *translator) wanted(m *methodInfo) bool {
	if tr.shell[m.class.name] {
		return false
	}
	if tr.want == nil || m.class.isLocal || m.bridge || m.implicit != "" || m.defaultOf != nil {
		return true
	}
	if m.name == "<clinit>" {
		return true
	}
	if tr.want[m.key()] {
		return true
	}
	// javac's tree spells an enum constructor as the source writes it.
	// The class file prepends the hidden String name and int ordinal,
	// and the closure names that descriptor. It is the same constructor.
	if m.isCtor && (m.class.isEnum || m.class.enumBody != nil) {
		return tr.want[methodKey(m.class.name, "<init>", enumCtorBytecode(m.desc))]
	}
	return false
}

// enumCtorBytecode is the class-file descriptor of an enum constructor
// whose source descriptor is sourceDesc.
func enumCtorBytecode(sourceDesc string) string {
	if !strings.HasPrefix(sourceDesc, "(") {
		return sourceDesc
	}
	return "(Ljava/lang/String;I" + sourceDesc[1:]
}

func sortDiagnostics(diags []Diagnostic) {
	sort.SliceStable(diags, func(i, j int) bool {
		a, b := diags[i], diags[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Method != b.Method {
			return a.Method < b.Method
		}
		return a.Message < b.Message
	})
}

// methodOf finds the method or constructor a chunk key names.
func (tr *translator) methodOf(key string) (*methodInfo, bool) {
	i := strings.IndexByte(key, '.')
	if i < 0 {
		return nil, false
	}
	c := tr.classes[key[:i]]
	if c == nil {
		return nil, false
	}
	for _, m := range c.methods {
		if m.key() == key {
			return m, true
		}
	}
	if key == methodKey(c.name, "<clinit>", "()V") && c.hasClinit {
		return &methodInfo{class: c, name: "<clinit>", desc: "()V", static: true}, true
	}
	return nil, false
}

// applyForced marks the methods that failed the check in an earlier
// round as stubs, each with a diagnostic naming the Java method.
func (tr *translator) applyForced() {
	var keys []string
	for k := range tr.forced {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		m, ok := tr.methodOf(k)
		if !ok {
			continue
		}
		tr.failed[k] = true
		line := 0
		if m.tree != nil {
			line = m.tree.Line
		} else if m.class.tree != nil {
			line = m.class.tree.Line
		}
		tr.diags = append(tr.diags, Diagnostic{File: m.class.javaPath(), Line: line, Class: m.class.name, Method: k, Kind: "internal", Message: "generated Go does not " + tr.forced[k]})
	}
}

// badDiag is the diagnostic of a failure that no stub could remove.
func (tr *translator) badDiag(b badChunk, lead string) Diagnostic {
	name := strings.TrimPrefix(b.key, "class ")
	if i := strings.IndexByte(name, '.'); i >= 0 {
		name = name[:i]
	}
	c := tr.classes[name]
	d := Diagnostic{Kind: "internal", Message: "generated Go does not " + b.kind + " (" + b.goFile + ":" + strconv.Itoa(b.goLine) + "), and it " + lead + b.msg}
	if c != nil {
		d.File, d.Class = c.javaPath(), c.name
		if c.tree != nil {
			d.Line = c.tree.Line
		}
		if m, ok := tr.methodOf(b.key); ok {
			d.Method = b.key
			if m.tree != nil {
				d.Line = m.tree.Line
			}
		}
	}
	return d
}

// classFieldSymbols is the Symbols account of a class's struct: what it
// embeds and its declared fields, instance fields first.
func (tr *translator) classFieldSymbols(c *classInfo) (embed string, fields []FieldSymbol) {
	if !c.isInterface {
		switch {
		case c.super != nil:
			embed = c.super.goName
		default:
			embed = tr.rootEmbed(c)
			if embed == "" {
				embed = "java.Object"
			}
		}
	}
	for _, static := range []bool{false, true} {
		for _, f := range c.fields {
			if f.static != static {
				continue
			}
			fs := FieldSymbol{Name: f.name, GoName: f.goName, GoType: tr.goType(f.typ), Descriptor: f.typ.descriptor(), Static: f.static, Final: f.final}
			if f.static {
				fs.GoName = c.goName + "_" + f.goName
				if c.hasClinit {
					fs.Ref = fs.GoName + "_ref"
				}
			}
			fields = append(fields, fs)
		}
	}
	return embed, fields
}
