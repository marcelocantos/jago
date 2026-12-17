// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"fmt"
	"go/token"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/packs"
)

// classInfo is one application class as the translator sees it.
type classInfo struct {
	name   string // internal name
	goName string
	file   string // a top-level class's Go file (nameFiles)
	mc     *model.Class
	tree   *frontend.Node

	isInterface, isEnum, isRecord, isAbstract, isFinal, isAnnotation bool

	super      *classInfo // application superclass, or nil
	superName  string     // internal name of the superclass ("" for an interface)
	interfaces []string

	outer    *classInfo // lexically enclosing class
	hasOuter bool       // instances carry the enclosing instance (outer_)
	isLocal  bool       // a local or anonymous class
	isAnon   bool
	enumBody *classInfo // for the class of an enum constant body: the enum
	captures []*capture // locals a local class captures, in first-use order
	capTh    bool       // a local class that captures the thread token

	env     *typeEnv
	methods []*methodInfo
	fields  []*fieldInfo
	inits   []*frontend.Node // instance initialiser blocks and field initialisers, in order
	statics []*frontend.Node // static ones

	family    *classInfo // union-find root
	hasClinit bool
	clinit    *methodInfo
	needsZero bool // has, or inherits, a String field
	subs      []*classInfo
	declares  map[string]*methodInfo // identity -> the method this class declares or acquires
}

type capture struct {
	id   int
	name string
	typ  *jtype
	goNm string
}

type fieldInfo struct {
	class  *classInfo
	name   string
	goName string
	typ    *jtype // erased
	static bool
	final  bool
	tree   *frontend.Node
	konst  bool // a compile-time constant
	// volatile fields are read and written through java.VGet and
	// java.VSet, which order the accesses of different goroutines.
	volatile bool
}

// methodInfo is one method or constructor.
type methodInfo struct {
	class *classInfo
	name  string
	desc  string
	tree  *frontend.Node
	sym   *frontend.Symbol

	static, private, abstract, final, isDefault, isCtor bool
	varargs                                             bool
	synthetic                                           bool // not written by the programmer
	bridge                                              bool // a javac bridge; target is what it calls
	target                                              *methodInfo
	implicit                                            string      // "accessor", "equals", "hashCode", "toString", "values", "valueOf"
	defaultOf                                           *methodInfo // an interface default this class acquires
	field                                               *fieldInfo  // for an accessor

	params []*jtype
	result *jtype
	env    *typeEnv

	goName  string // Go name without receiver or class prefix
	suffix  string // overload suffix (constructors)
	virtual bool   // split into a dispatcher and __impl
	root    bool   // emits the dispatcher
	forward string // exported name the runtime calls ("ToString")
	// forwardRef is the model entry the forwarder implements ("type.key"),
	// for Args.Cover.
	forwardRef string
	// forwardTh is set when the modelled member this method overrides
	// is thread: true: the runtime passes the token to the forwarder,
	// so the method takes it.
	forwardTh bool
	slot      *slot

	bodyTh bool // the body needs the thread token
}

// slot is one virtual method: every declaration that overrides or
// implements the same name and descriptor in a class family.
type slot struct {
	key     string
	methods []*methodInfo
	thread  bool
	advised bool
}

func (m *methodInfo) key() string { return methodKey(m.class.name, m.name, m.desc) }

// thread reports whether the method's Go signature takes the token.
func (m *methodInfo) thread() bool {
	if m.slot != nil {
		return m.slot.thread
	}
	return m.bodyTh && !m.class.capTh
}

// callName is the Go name callers use.
func (m *methodInfo) callName() string { return m.goName }

// implName is the Go name of the method that holds the body.
func (m *methodInfo) implName() string {
	if m.virtual {
		return m.goName + "__impl"
	}
	return m.goName
}

func (c *classInfo) top() *classInfo {
	for c.outer != nil {
		c = c.outer
	}
	return c
}

func (c *classInfo) pkgPath() string {
	if i := strings.LastIndexByte(c.name, '/'); i >= 0 {
		return c.name[:i]
	}
	return ""
}

func (c *classInfo) fileName() string {
	t := c.top()
	simple := t.name[strings.LastIndexByte(t.name, '/')+1:]
	pkg := strings.ReplaceAll(t.pkgPath(), "/", "_")
	if pkg == "" {
		// The unnamed package: Go ignores a file whose name starts
		// with an underscore.
		pkg = "unnamed_package"
	}
	if t.file != "" {
		return t.file
	}
	return goFileName(pkg + "__" + simple)
}

// goFileName makes a file name the go tool builds: a name whose last
// '_'-separated element is "test", an operating system or an
// architecture is a test file or a build constraint, so it gets "_j".
func goFileName(base string) string {
	last := base[strings.LastIndexByte(base, '_')+1:]
	if last == "test" || goosArch[strings.ToLower(last)] {
		base += "_j"
	}
	return base + ".go"
}

var goosArch = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd
		openbsd plan9 solaris wasip1 windows zos 386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips
		mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc
		sparc64 wasm`) {
		goosArch[w] = true
	}
}

// nameFiles gives each top-level class its file, distinct from the
// others even on a file system that ignores case.
func (tr *translator) nameFiles() {
	folded := map[string]bool{}
	for _, name := range tr.order {
		c := tr.classes[name]
		if c.top() != c {
			continue
		}
		f := c.fileName()
		for i := 2; folded[strings.ToLower(f)]; i++ {
			f = strings.TrimSuffix(c.fileName(), ".go") + "_" + strconv.Itoa(i) + ".go"
		}
		folded[strings.ToLower(f)] = true
		c.file = f
	}
}

// javaPath is the source file as package path plus file name: stable
// across machines.
func (c *classInfo) javaPath() string {
	t := c.top()
	src := t.mc.Decl.SourceFile
	if src == "" {
		src = t.name[strings.LastIndexByte(t.name, '/')+1:] + ".java"
	}
	if p := t.pkgPath(); p != "" {
		return p + "/" + src
	}
	return src
}

// javaDotted is the binary name with dots: what Class.getName returns.
func (c *classInfo) javaDotted() string { return strings.ReplaceAll(c.name, "/", ".") }

func (c *classInfo) simpleName() string {
	if c.isAnon {
		return ""
	}
	return c.tree.Str("simpleName")
}

// isSubclassOf reports whether c is other or a subclass of it.
func (c *classInfo) isSubclassOf(other *classInfo) bool {
	for k := c; k != nil; k = k.super {
		if k == other {
			return true
		}
	}
	return false
}

// implements reports whether c's type is a subtype of the application
// interface iface.
func (tr *translator) implements(c *classInfo, iface string) bool {
	seen := map[string]bool{}
	var walk func(k *classInfo) bool
	walk = func(k *classInfo) bool {
		for ; k != nil; k = k.super {
			if k.name == iface {
				return true
			}
			for _, in := range k.interfaces {
				if in == iface {
					return true
				}
				if seen[in] {
					continue
				}
				seen[in] = true
				if ic := tr.classes[in]; ic != nil && walk(ic) {
					return true
				}
			}
		}
		return false
	}
	return walk(c)
}

func find(c *classInfo) *classInfo {
	for c.family != c {
		c.family = c.family.family
		c = c.family
	}
	return c
}

func union(a, b *classInfo) {
	ra, rb := find(a), find(b)
	if ra == rb {
		return
	}
	if ra.name < rb.name {
		rb.family = ra
	} else {
		ra.family = rb
	}
}

var goKeywords = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true, "default": true,
	"defer": true, "else": true, "fallthrough": true, "for": true, "func": true, "go": true,
	"goto": true, "if": true, "import": true, "interface": true, "map": true, "package": true,
	"range": true, "return": true, "select": true, "struct": true, "switch": true, "type": true,
	"var": true,
}

var goPredeclared = map[string]bool{
	"any": true, "bool": true, "byte": true, "comparable": true, "complex64": true, "complex128": true,
	"error": true, "float32": true, "float64": true, "int": true, "int8": true, "int16": true,
	"int32": true, "int64": true, "rune": true, "string": true, "uint": true, "uint8": true,
	"uint16": true, "uint32": true, "uint64": true, "uintptr": true, "true": true, "false": true,
	"iota": true, "nil": true, "append": true, "cap": true, "clear": true, "close": true,
	"complex": true, "copy": true, "delete": true, "imag": true, "len": true, "make": true,
	"max": true, "min": true, "new": true, "panic": true, "print": true, "println": true,
	"real": true, "recover": true, "init": true, "main": true, "_": true,
}

// reservedMembers are Go method names the encoding itself gives every
// object; a Java member with one of these names is renamed.
var reservedMembers = map[string]bool{
	"Self": true, "SetSelf": true, "Class_": true, "Object": true, "Enum": true,
}

// goIdent makes a Java identifier a Go one.
func goIdent(name string) string {
	if !token.IsIdentifier(name) || goKeywords[name] || strings.HasPrefix(name, "j0") {
		return escapedIdent(name)
	}
	return name
}

// memberIdent is the Go name of a Java method or local variable. The
// encoding generates names of its own in the same scopes, all of a shape
// a Java name is kept out of: exported names (forwarders such as
// ToString, Self, SetSelf, Class_, As_X), names with a double underscore
// (temporaries p__1, m__impl, m__proxy, overload suffixes m__int), and
// the prefixes init_, cap_, outer_ and th_. A Java name of one of those
// shapes, a Go keyword, a name with '$', or one that begins with the
// escape prefix "j0" is escaped: "j0" followed by the name with each '_'
// written "_u" and each '$' written "_S". The escaped form has no double
// underscore, the mapping is injective, and no escaped name is an
// unescaped one (none of those begins with "j0"), so two Java names never
// meet, and no Java name meets a generated one.
func memberIdent(name string) string {
	if !generatedShape(name) && !goKeywords[name] && token.IsIdentifier(name) {
		return name
	}
	return escapedIdent(name)
}

// Java also accepts currency symbols and combining marks. Encode each
// non-Go rune between delimiters, escaping literal underscores first.
func escapedIdent(name string) string {
	var b strings.Builder
	b.WriteString("j0")
	for _, r := range name {
		switch r {
		case '_':
			b.WriteString("_u")
		case '$':
			b.WriteString("_S")
		default:
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			} else {
				fmt.Fprintf(&b, "_x%xz", r)
			}
		}
	}
	return b.String()
}

// generatedShape reports whether a Java name has the shape of a name the
// encoding generates (see memberIdent).
func generatedShape(name string) bool {
	if name == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r) || strings.Contains(name, "__") || strings.ContainsRune(name, '$') ||
		strings.HasPrefix(name, "j0") || strings.HasPrefix(name, "init_") || strings.HasPrefix(name, "cap_") ||
		strings.HasPrefix(name, "outer_") || strings.HasPrefix(name, "th_") || name == "th"
}

func mangleType(t *jtype) string {
	switch t.k {
	case '[':
		return mangleType(t.elem) + "Arr"
	case 'L':
		s := t.name[strings.LastIndexByte(t.name, '/')+1:]
		return goIdent(strings.ReplaceAll(s, "$", "_"))
	}
	if n, ok := primJava[t.k]; ok {
		return n
	}
	return "X"
}

func mangleParams(params []*jtype) string {
	if len(params) == 0 {
		return "__"
	}
	parts := make([]string, len(params))
	for i, p := range params {
		parts[i] = mangleType(p)
	}
	return "__" + strings.Join(parts, "_")
}

func capitalize(s string) string {
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func classKind(n *frontend.Node) bool {
	switch n.Kind {
	case "CLASS", "INTERFACE", "ENUM", "RECORD", "ANNOTATION_TYPE":
		return true
	}
	return false
}

func flagsOf(n *frontend.Node) map[string]bool {
	out := map[string]bool{}
	if mods := n.Child("modifiers"); mods != nil {
		if fl, ok := mods.Props["flags"].([]string); ok {
			for _, f := range fl {
				out[f] = true
			}
		}
	}
	return out
}

// build prepares everything emission needs.
func (tr *translator) build() error {
	for _, name := range tr.m.Names {
		mc := tr.m.Classes[name]
		if mc.Tree == nil {
			continue
		}
		c := &classInfo{name: name, mc: mc, tree: mc.Tree, declares: map[string]*methodInfo{}}
		c.family = c
		acc := mc.Decl.Access
		c.isInterface = acc&classfile.AccInterface != 0
		c.isAnnotation = acc&classfile.AccAnnotation != 0
		// The class of an enum constant's body is an ENUM tree too; it
		// extends the enum, not java.lang.Enum.
		c.isEnum = mc.Tree.Kind == "ENUM" && mc.Decl.Super == "java/lang/Enum"
		c.isRecord = mc.Tree.Kind == "RECORD"
		c.isAbstract = acc&classfile.AccAbstract != 0
		c.isFinal = acc&classfile.AccFinal != 0
		c.superName = mc.Decl.Super
		c.interfaces = append(c.interfaces, mc.Decl.Interfaces...)
		tr.classes[name] = c
		tr.order = append(tr.order, name)
	}
	sort.Strings(tr.order)
	for _, name := range tr.order {
		c := tr.classes[name]
		if !c.isInterface {
			c.super = tr.classes[c.superName]
			if c.super != nil {
				c.super.subs = append(c.super.subs, c)
			}
		}
	}
	// Lexical structure: outer classes, contexts, members.
	visited := map[*frontend.Node]bool{}
	for _, name := range tr.order {
		c := tr.classes[name]
		if !visited[c.tree] {
			tr.walkClass(c, nil, true, nil, visited)
		}
	}
	tr.settleClinit()
	tr.nameClasses()
	tr.nameFiles()
	// Request sets.
	tr.emit = map[string]bool{}
	for _, name := range tr.args.Classes {
		name = strings.ReplaceAll(name, ".", "/")
		c := tr.classes[name]
		if c == nil {
			return fmt.Errorf("translate: class %s has no source tree in the model", name)
		}
		// Annotation types in the request set are emitted. An @Around
		// advice takes the annotation as a parameter (Role.value), and
		// skipping the type leaves the advice referring to a Go type
		// that was never declared. Other unmodelled annotations are
		// simply not in the request set.
		tr.emit[name] = true
	}
	for _, name := range tr.order {
		c := tr.classes[name]
		// A local class goes with its enclosing emitted class; the class
		// of an enum constant body goes with its enum.
		if c.isLocal && c.outer != nil {
			for o := c.outer; o != nil; o = o.outer {
				if tr.emit[o.name] && !c.isAnnotation {
					tr.emit[name] = true
					break
				}
			}
		}
	}
	if tr.args.Methods != nil {
		tr.want = map[string]bool{}
		for _, k := range tr.args.Methods {
			tr.want[k] = true
		}
	}
	tr.advised = map[string]bool{}
	for _, k := range tr.args.Advised {
		tr.advised[k] = true
	}
	tr.failed = map[string]bool{}
	tr.calls = map[string]map[string]bool{}
	tr.samCache = map[string]*samInfo{}
	tr.supCache = map[string][]string{}
	tr.implicitMembers()
	tr.declareShells()
	tr.families()
	tr.nameMembers()
	for tr.allocPackageNames() {
		tr.nameMembers()
	}
	tr.dispatch()
	tr.threads()
	tr.allocStructNames()
	return nil
}

// walkClass fills in a class's lexical context and members, and
// recurses into the classes declared inside it.
func (tr *translator) walkClass(c *classInfo, outer *classInfo, staticCtx bool, env *typeEnv, visited map[*frontend.Node]bool) {
	visited[c.tree] = true
	c.outer = outer
	fl := flagsOf(c.tree)
	simple := c.tree.Str("simpleName")
	if outer != nil {
		member := false
		for _, mem := range outer.tree.Children("members") {
			if mem == c.tree {
				member = true
			}
		}
		c.isAnon = simple == ""
		c.isLocal = !member
		switch {
		case c.isInterface || c.isEnum || c.isRecord || c.isAnnotation:
			c.hasOuter = false
		case member:
			c.hasOuter = !fl["static"] && !outer.isInterface
		default:
			c.hasOuter = !staticCtx
		}
		if c.isAnon && outer.isEnum && c.superName == outer.name {
			c.enumBody = outer
			c.hasOuter = false
		}
	}
	c.env = &typeEnv{vars: map[string]*jtype{}, parent: env}
	for _, tp := range c.tree.Children("typeParameters") {
		c.env.vars[tp.Str("name")] = tr.boundOf(tp, c.env)
	}
	if c.isLocal {
		c.captures = capturedLocals(c.tree)
		for _, cp := range c.captures {
			cp.typ = tr.erase(cp.typ, c.env)
		}
	}
	for _, mem := range c.tree.Children("members") {
		switch {
		case mem.Kind == "METHOD":
			m := tr.newMethod(c, mem)
			c.methods = append(c.methods, m)
			tr.walkBody(mem, c, m.static, m.env, visited)
		case mem.Kind == "VARIABLE":
			f := tr.newField(c, mem)
			c.fields = append(c.fields, f)
			if init := mem.Child("initializer"); init != nil {
				if f.static {
					if !f.konst {
						c.statics = append(c.statics, mem)
					}
				} else {
					c.inits = append(c.inits, mem)
				}
				tr.walkBody(init, c, f.static, c.env, visited)
			}
		case mem.Kind == "BLOCK":
			if mem.Bool("isStatic") {
				c.statics = append(c.statics, mem)
			} else {
				c.inits = append(c.inits, mem)
			}
			tr.walkBody(mem, c, mem.Bool("isStatic"), c.env, visited)
		case classKind(mem):
			if k := tr.classOfNode(mem); k != nil {
				tr.walkClass(k, c, true, c.env, visited)
			}
		}
	}
	c.hasClinit = len(c.statics) > 0 || c.isEnum
}

// declaresConcrete reports whether an interface declares an instance
// method with a body: a default method or a private instance method.
// HotSpot initialises such an interface with a class that implements
// it (its declares_nonstatic_concrete_methods; JLS 12.4.2 step 7 says
// "default method", and the JVM counts private instance methods too:
// case clinit_matrix, scenario 7).
func declaresConcrete(c *classInfo) bool {
	if !c.isInterface {
		return false
	}
	for _, m := range c.methods {
		if !m.static && !m.abstract && !m.isCtor && m.name != "<clinit>" {
			return true
		}
	}
	return false
}

// hasConcrete reports whether an interface or one of its application
// superinterfaces declares a concrete instance method.
func (tr *translator) hasConcrete(c *classInfo, seen map[*classInfo]bool) bool {
	if seen[c] {
		return false
	}
	seen[c] = true
	if declaresConcrete(c) {
		return true
	}
	for _, n := range c.interfaces {
		if ic := tr.classes[n]; ic != nil && tr.hasConcrete(ic, seen) {
			return true
		}
	}
	return false
}

// initInterfaces lists, in the JVM's order, the superinterfaces whose
// initialisation a class's initialisation triggers (JLS 12.4.2 step 7,
// as HotSpot's InstanceKlass::initialize_super_interfaces enumerates
// them): for each interface the class directly implements, left to
// right, first that interface's own superinterfaces when any of them
// declares a concrete method, depth first, then the interface itself
// if it declares one. The interfaces of the superclass are not listed:
// the superclass's initialisation, which comes first, triggers them.
// Only interfaces with a static initialiser are returned; the others
// have nothing to run.
func (tr *translator) initInterfaces(c *classInfo) []*classInfo {
	var out []*classInfo
	listed := map[*classInfo]bool{}
	var walk func(names []string)
	walk = func(names []string) {
		for _, n := range names {
			ic := tr.classes[n]
			if ic == nil || !ic.isInterface {
				continue
			}
			if tr.hasConcrete(ic, map[*classInfo]bool{}) {
				walk(ic.interfaces)
			}
			if declaresConcrete(ic) && ic.hasClinit && !listed[ic] {
				listed[ic] = true
				out = append(out, ic)
			}
		}
	}
	if !c.isInterface {
		walk(c.interfaces)
	}
	return out
}

// settleClinit gives a class an initialiser when it has no static
// initialiser of its own but its initialisation must initialise a
// superclass or a superinterface that has one: the class's _clinit is
// then the trigger for them.
func (tr *translator) settleClinit() {
	done := map[*classInfo]bool{}
	var settle func(c *classInfo)
	settle = func(c *classInfo) {
		if done[c] {
			return
		}
		done[c] = true
		if c.isInterface || c.hasClinit {
			return
		}
		if c.super != nil {
			settle(c.super)
			if c.super.hasClinit {
				c.hasClinit = true
				return
			}
		}
		if len(tr.initInterfaces(c)) > 0 {
			c.hasClinit = true
		}
	}
	for _, name := range tr.order {
		settle(tr.classes[name])
	}
}

func (tr *translator) classOfNode(n *frontend.Node) *classInfo {
	if n.Sym == nil {
		return nil
	}
	return tr.classes[n.Sym.Owner]
}

// walkBody finds the classes declared inside a method body or an
// initialiser.
func (tr *translator) walkBody(n *frontend.Node, c *classInfo, staticCtx bool, env *typeEnv, visited map[*frontend.Node]bool) {
	n.Walk(func(x *frontend.Node) bool {
		if x == n {
			return true
		}
		if classKind(x) {
			if k := tr.classOfNode(x); k != nil && !visited[x] {
				tr.walkClass(k, c, staticCtx, env, visited)
			}
			return false
		}
		return true
	})
}

func (tr *translator) boundOf(tp *frontend.Node, env *typeEnv) *jtype {
	bounds := tp.Children("bounds")
	if len(bounds) == 0 {
		return tObject
	}
	b := parseType(bounds[0].Type)
	if b.k == 'T' {
		return env.lookup(b.name)
	}
	return &jtype{k: b.k, name: b.name, elem: b.elem}
}

func isLocalSym(s *frontend.Symbol) bool {
	if s == nil {
		return false
	}
	switch s.Kind {
	case "LOCAL_VARIABLE", "PARAMETER", "EXCEPTION_PARAMETER", "RESOURCE_VARIABLE", "BINDING_VARIABLE":
		return true
	}
	return false
}

// capturedLocals lists the local variables a class body uses but does
// not declare.
func capturedLocals(class *frontend.Node) []*capture {
	declared := map[int]bool{}
	class.Walk(func(n *frontend.Node) bool {
		if n.Kind == "VARIABLE" && isLocalSym(n.Sym) {
			declared[n.Sym.ID] = true
		}
		return true
	})
	var out []*capture
	seen := map[int]bool{}
	for _, mem := range class.Children("members") {
		mem.Walk(func(n *frontend.Node) bool {
			if n.Kind == "IDENTIFIER" && isLocalSym(n.Sym) && !declared[n.Sym.ID] && !seen[n.Sym.ID] {
				seen[n.Sym.ID] = true
				out = append(out, &capture{id: n.Sym.ID, name: n.Sym.Name, typ: parseType(n.Type)})
			}
			return true
		})
	}
	return out
}

func (tr *translator) newMethod(c *classInfo, n *frontend.Node) *methodInfo {
	s := n.Sym
	fl := flagsOf(n)
	m := &methodInfo{class: c, name: s.Name, desc: s.Desc, tree: n, sym: s}
	m.static = s.Static
	m.private = s.Private
	m.abstract = s.Abstract || (c.isInterface && n.Child("body") == nil && !s.Static)
	m.final = s.Final
	m.isDefault = s.Default
	m.isCtor = s.Name == "<init>"
	m.varargs = s.Varargs
	_ = fl
	m.env = &typeEnv{vars: map[string]*jtype{}, parent: c.env}
	for _, tp := range n.Children("typeParameters") {
		m.env.vars[tp.Str("name")] = tr.boundOf(tp, m.env)
	}
	m.params, m.result = descTypes(s.Desc)
	return m
}

func (tr *translator) newField(c *classInfo, n *frontend.Node) *fieldInfo {
	s := n.Sym
	f := &fieldInfo{class: c, name: s.Name, tree: n, static: s.Static, final: s.Final, volatile: flagsOf(n)["volatile"]}
	f.typ = parseType(s.Desc)
	f.konst = len(s.Const) > 0
	return f
}

// implicitMembers adds the methods javac writes without a tree that
// translated code can call: record members, enum values/valueOf and
// bridges.
func (tr *translator) implicitMembers() {
	for _, name := range tr.order {
		c := tr.classes[name]
		has := func(name, desc string) bool {
			for _, m := range c.methods {
				if m.name == name && m.desc == desc {
					return true
				}
			}
			return false
		}
		add := func(kind, name, desc string, static bool) *methodInfo {
			m := &methodInfo{class: c, name: name, desc: desc, implicit: kind, synthetic: true, static: static, env: c.env, final: true}
			m.params, m.result = descTypes(desc)
			c.methods = append(c.methods, m)
			return m
		}
		if c.isRecord {
			for _, f := range c.fields {
				if f.static {
					continue
				}
				desc := "()" + f.typ.String()
				if !has(f.name, desc) {
					add("accessor", f.name, desc, false).field = f
				}
			}
			if !has("equals", "(Ljava/lang/Object;)Z") {
				add("equals", "equals", "(Ljava/lang/Object;)Z", false)
			}
			if !has("hashCode", "()I") {
				add("hashCode", "hashCode", "()I", false)
			}
			if !has("toString", "()Ljava/lang/String;") {
				add("toString", "toString", "()Ljava/lang/String;", false)
			}
		}
		if c.isEnum {
			add("values", "values", "()[L"+c.name+";", true)
			add("valueOf", "valueOf", "(Ljava/lang/String;)L"+c.name+";", true)
		}
		// Bridges: javac wrote them; the class file says what each calls.
		for _, md := range c.mc.Decl.Methods {
			if md.Access&classfile.AccBridge == 0 || md.Access&classfile.AccStatic != 0 || has(md.Name, md.Descriptor) {
				continue
			}
			if md.Code == nil {
				continue
			}
			var target *methodInfo
			for i := range md.Code.Refs {
				r := &md.Code.Refs[i]
				if !r.IsInvoke() || r.Dynamic != nil || r.Member.Name != md.Name {
					continue
				}
				for k := c; k != nil && target == nil; k = k.super {
					for _, m := range k.methods {
						if m.name == r.Member.Name && m.desc == r.Member.Descriptor && !m.bridge {
							target = m
							break
						}
					}
				}
				break
			}
			if target == nil {
				continue
			}
			b := add("", md.Name, md.Descriptor, false)
			b.bridge, b.target, b.final = true, target, false
		}
	}
}

// families groups classes related by inheritance and assigns every
// virtual method its slot.
func (tr *translator) families() {
	for _, name := range tr.order {
		c := tr.classes[name]
		if c.super != nil {
			union(c, c.super)
		}
		for _, in := range c.interfaces {
			if ic := tr.classes[in]; ic != nil {
				union(c, ic)
			}
		}
	}
	tr.slots = map[string]*slot{}
	for _, name := range tr.order {
		c := tr.classes[name]
		for _, m := range c.methods {
			if m.static || m.isCtor || m.private {
				continue
			}
			tr.slotFor(m)
		}
	}
	tr.acquireDefaults()
}

func (tr *translator) slotFor(m *methodInfo) {
	key := find(m.class).name + "|" + m.name + m.desc
	s := tr.slots[key]
	if s == nil {
		s = &slot{key: key}
		tr.slots[key] = s
	}
	s.methods = append(s.methods, m)
	m.slot = s
	m.class.declares[m.name+m.desc] = m
}

// superInterfaces lists the application interfaces a class or
// interface inherits from, nearest first.
func (tr *translator) superInterfaces(c *classInfo) []*classInfo {
	var out []*classInfo
	seen := map[*classInfo]bool{}
	var visit func(names []string)
	visit = func(names []string) {
		var next []string
		for _, n := range names {
			ic := tr.classes[n]
			if ic == nil || seen[ic] {
				continue
			}
			seen[ic] = true
			out = append(out, ic)
			next = append(next, ic.interfaces...)
		}
		if len(next) > 0 {
			visit(next)
		}
	}
	for k := c; k != nil; k = k.super {
		visit(k.interfaces)
		if c.isInterface {
			break
		}
	}
	return out
}

// classDeclares finds the declaration of an identity in a class or
// its superclasses.
func (c *classInfo) classDeclares(id string) *methodInfo {
	for k := c; k != nil; k = k.super {
		if m := k.declares[id]; m != nil {
			return m
		}
	}
	return nil
}

// acquireDefaults gives every class a forwarder for each interface
// default method it inherits and does not implement.
func (tr *translator) acquireDefaults() {
	// Superclasses first, so a subclass sees what its parent acquired.
	var ordered []*classInfo
	var add func(c *classInfo)
	done := map[*classInfo]bool{}
	add = func(c *classInfo) {
		if done[c] {
			return
		}
		done[c] = true
		if c.super != nil {
			add(c.super)
		}
		ordered = append(ordered, c)
	}
	for _, name := range tr.order {
		if c := tr.classes[name]; !c.isInterface {
			add(c)
		}
	}
	for _, c := range ordered {
		ifaces := tr.superInterfaces(c)
		// Candidate defaults by identity, most specific interface first.
		cands := map[string][]*methodInfo{}
		var ids []string
		for _, ic := range ifaces {
			for _, m := range ic.methods {
				if m.static || m.private || m.slot == nil {
					continue
				}
				id := m.name + m.desc
				if _, ok := cands[id]; !ok {
					ids = append(ids, id)
				}
				cands[id] = append(cands[id], m)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			if c.classDeclares(id) != nil {
				// Declared by the class chain. A parent's acquired
				// default is re-resolved below only if this class
				// brings a more specific one.
				if d := c.classDeclares(id); d.defaultOf == nil || d.class == c {
					continue
				}
			}
			// The most specific declaration: one whose interface no
			// other candidate's interface extends.
			var best *methodInfo
			for _, m := range cands[id] {
				specific := true
				for _, o := range cands[id] {
					if o != m && tr.implements(o.class, m.class.name) {
						specific = false
					}
				}
				if specific {
					best = m
					break
				}
			}
			if best == nil || !best.isDefault {
				continue
			}
			if prev := c.classDeclares(id); prev != nil && prev.defaultOf == best {
				continue
			}
			fw := &methodInfo{class: c, name: best.name, desc: best.desc, defaultOf: best, synthetic: true, env: c.env}
			fw.params, fw.result = best.params, best.result
			c.methods = append(c.methods, fw)
			tr.slotFor(fw)
		}
	}
}

// nameClasses assigns Go type names.
func (tr *translator) nameClasses() {
	count := map[string]int{}
	base := func(c *classInfo) string {
		s := c.name[strings.LastIndexByte(c.name, '/')+1:]
		return goIdent(strings.ReplaceAll(s, "$", "_"))
	}
	for _, name := range tr.order {
		count[base(tr.classes[name])]++
	}
	tr.topNames = map[string]bool{}
	for _, name := range tr.order {
		c := tr.classes[name]
		c.goName = base(c)
		if count[c.goName] > 1 || goPredeclared[c.goName] || tr.imports[c.goName] != "" {
			c.goName = goIdent(strings.NewReplacer("/", "_", "$", "_").Replace(c.name))
		}
		tr.topNames[c.goName] = true
	}
}

// packageNames are the package-level Go names a class can emit: its
// type, class object, cast, initialiser and enum values, its static
// fields with their accessors, its static methods, the default bodies of
// an interface, its constructors, and the adapter of a functional
// interface. Every form is listed whether or not the class emits it.
func (tr *translator) packageNames(c *classInfo) []string {
	x := c.goName
	out := []string{x, x + "_class", x + "_cast", x + "_clinit", x + "_init_", x + "_values_", x + "__fn", "New_" + x + "__fn"}
	for _, m := range c.methods {
		switch {
		case m.isCtor:
			out = append(out, "New_"+x+m.suffix)
		case m.static:
			out = append(out, x+"_"+m.goName)
		case c.isInterface:
			out = append(out, x+"_"+m.goName, x+"_"+m.goName+"__default")
		}
	}
	for _, f := range c.fields {
		if f.static {
			out = append(out, x+"_"+f.goName, x+"_"+f.goName+"_ref")
		}
	}
	return out
}

// allocPackageNames makes the package-level names of all classes
// distinct. A class whose own members meet its generated names (a
// static method `cast` and the class's X_cast) has the member renamed;
// two classes whose names meet (class A's static `b_c` and class A_b's
// static `c`) have the later class renamed, and then it reports true:
// the members must be named again for the new class name.
func (tr *translator) allocPackageNames() bool {
	taken := map[string]string{}
	for k := range tr.imports {
		taken[k] = "import"
	}
	for k := range goPredeclared {
		taken[k] = "predeclared"
	}
	for _, k := range []string{"main", "init", "JagoMain"} {
		taken[k] = "entry"
	}
	for _, name := range tr.order {
		c := tr.classes[name]
		// The class's own names first: a member renamed until its two
		// forms meet nothing of the class's.
		own := map[string]bool{}
		for _, g := range []string{"", "_class", "_cast", "_clinit", "_init_", "_values_", "__fn"} {
			own[c.goName+g] = true
		}
		for _, m := range c.methods {
			if !m.static || m.isCtor {
				continue
			}
			for own[c.goName+"_"+m.goName] {
				m.goName += "_"
			}
			own[c.goName+"_"+m.goName] = true
		}
		for _, f := range c.fields {
			if !f.static {
				continue
			}
			for own[c.goName+"_"+f.goName] || own[c.goName+"_"+f.goName+"_ref"] {
				f.goName += "_f"
			}
			own[c.goName+"_"+f.goName] = true
			own[c.goName+"_"+f.goName+"_ref"] = true
		}
		for _, n := range tr.packageNames(c) {
			if prev, ok := taken[n]; ok && prev != c.name {
				// Rename this class: a suffix no Java name ends in
				// (memberIdent escapes a double underscore).
				c.goName += "__" + strconv.Itoa(len(tr.order))
				for taken[c.goName] != "" {
					c.goName += "_"
				}
				tr.topNames[c.goName] = true
				return true
			}
		}
		for _, n := range tr.packageNames(c) {
			taken[n] = c.name
		}
	}
	tr.topNames = map[string]bool{}
	for n := range taken {
		tr.topNames[n] = true
	}
	return false
}

// allocStructNames makes the field names of each class's struct
// distinct from every method its Go type has (its own, those promoted
// from what it embeds, the encoding's: Self, Class_, As_X, init_X,
// forwarders, m__impl, m__proxy) and from each other.
func (tr *translator) allocStructNames() {
	fams := map[*classInfo][]*classInfo{}
	for _, name := range tr.order {
		c := tr.classes[name]
		fams[find(c)] = append(fams[find(c)], c)
	}
	for _, name := range tr.order {
		c := tr.classes[name]
		if find(c) != c {
			continue
		}
		used := map[string]bool{"outer_": true, "th_": true, "Object": true, "Enum": true}
		for _, k := range fams[c] {
			used[k.goName] = true
			used["As_"+k.goName] = true
			for _, m := range k.methods {
				if m.static {
					continue
				}
				used[m.goName] = true
				used[m.goName+"__impl"] = true
				used[m.goName+"__proxy"] = true
				used[capitalize(m.name)] = true
			}
			for _, cp := range k.captures {
				used[cp.goNm] = true
			}
		}
		fieldNames := map[string]bool{}
		for _, k := range fams[c] {
			for _, f := range k.fields {
				if f.static {
					continue
				}
				for used[f.goName] || fieldNames[f.goName] {
					f.goName += "_f"
				}
				fieldNames[f.goName] = true
			}
		}
	}
}

// nameMembers assigns Go names to methods and fields.
func (tr *translator) nameMembers() {
	tr.methodGoIDs = map[string]string{}
	tr.methodAlt = map[string]string{}
	// Instance methods: per family and Java name, the set of
	// descriptors decides whether a suffix is needed.
	type famName struct {
		fam  *classInfo
		name string
	}
	descs := map[famName]map[string]bool{}
	methodNames := map[famName]bool{}
	fieldOwners := map[famName][]*fieldInfo{}
	for _, name := range tr.order {
		c := tr.classes[name]
		for _, m := range c.methods {
			if m.static || m.isCtor {
				continue
			}
			k := famName{find(c), m.name}
			if descs[k] == nil {
				descs[k] = map[string]bool{}
			}
			descs[k][m.desc] = true
			methodNames[k] = true
		}
		for _, f := range c.fields {
			if !f.static {
				k := famName{find(c), f.name}
				fieldOwners[k] = append(fieldOwners[k], f)
			}
		}
	}
	suffixFor := func(all map[string]bool, desc string) string {
		if len(all) <= 1 {
			return ""
		}
		params, result := descTypes(desc)
		s := mangleParams(params)
		// Two descriptors with the same parameters differ in result:
		// a covariant bridge.
		for other := range all {
			if other == desc {
				continue
			}
			op, _ := descTypes(other)
			if mangleParams(op) == s {
				return s + "__r" + mangleType(result)
			}
		}
		return s
	}
	for _, name := range tr.order {
		c := tr.classes[name]
		staticDescs := map[string]map[string]bool{}
		ctorDescs := map[string]bool{}
		for _, m := range c.methods {
			switch {
			case m.isCtor:
				ctorDescs[m.desc] = true
			case m.static:
				if staticDescs[m.name] == nil {
					staticDescs[m.name] = map[string]bool{}
				}
				staticDescs[m.name][m.desc] = true
			}
		}
		for _, m := range c.methods {
			base := memberIdent(m.name)
			switch {
			case m.isCtor:
				m.suffix = suffixFor(ctorDescs, m.desc)
				m.goName = "init_" + c.goName + m.suffix
			case m.static:
				m.goName = base + suffixFor(staticDescs[m.name], m.desc)
			default:
				m.goName = base + suffixFor(descs[famName{find(c), m.name}], m.desc)
			}
		}
		// Two Java methods whose names and suffixes meet (m(Foo_Bar) and
		// m(Foo$Bar)) are told apart by a counter, the same in every
		// class of the family.
		for _, m := range c.methods {
			if m.isCtor {
				continue
			}
			key := m.goName
			if !m.static {
				key = fmt.Sprintf("%p:%s", find(c), m.goName)
			} else {
				key = c.name + ":" + m.goName
			}
			id := m.name + m.desc
			if prev, ok := tr.methodGoIDs[key]; ok && prev != id {
				if alt, ok := tr.methodAlt[key+"|"+id]; ok {
					m.goName = alt
					continue
				}
				for i := 2; ; i++ {
					alt := m.goName + "_" + strconv.Itoa(i)
					altKey := strings.TrimSuffix(key, m.goName) + alt
					if _, taken := tr.methodGoIDs[altKey]; !taken {
						tr.methodGoIDs[altKey] = id
						tr.methodAlt[key+"|"+id] = alt
						m.goName = alt
						break
					}
				}
				continue
			}
			tr.methodGoIDs[key] = id
		}
		for _, f := range c.fields {
			f.goName = goIdent(f.name)
			if f.static {
				continue
			}
			k := famName{find(c), f.name}
			switch {
			case len(fieldOwners[k]) > 1:
				f.goName += "_f_" + c.goName
			case methodNames[k] || reservedMembers[f.goName] || tr.topNames[f.goName] || generatedShape(f.goName) || goKeywords[f.name]:
				f.goName += "_f"
			}
		}
		// A class's own static names must not collide with each other
		// across kinds (a static field and a static method of one name).
		for _, f := range c.fields {
			if !f.static {
				continue
			}
			for _, m := range c.methods {
				if m.static && m.goName == f.goName {
					f.goName += "_f"
					break
				}
			}
		}
	}
}

// dispatch decides which methods are split into a dispatcher and an
// implementation: those that are overridden along a superclass chain.
func (tr *translator) dispatch() {
	for _, s := range tr.slots {
		for _, m := range s.methods {
			if m.class.isInterface {
				continue
			}
			// An ancestor class declaring the same slot?
			hasAncestor := false
			for k := m.class.super; k != nil; k = k.super {
				if d := k.declares[m.name+m.desc]; d != nil && d.slot == s {
					hasAncestor = true
					break
				}
			}
			hasDescendant := false
			for _, o := range s.methods {
				if o != m && !o.class.isInterface && o.class != m.class && o.class.isSubclassOf(m.class) {
					hasDescendant = true
					break
				}
			}
			m.virtual = hasAncestor || hasDescendant
			m.root = m.virtual && !hasAncestor
		}
	}
	// Forwarders: a method that overrides or implements a modelled
	// member is also reachable under the exported name the runtime
	// calls.
	for _, name := range tr.order {
		c := tr.classes[name]
		if c.isInterface {
			continue
		}
		supers := tr.modelSupertypes(c)
		for _, m := range c.methods {
			if m.static || m.isCtor || m.private {
				continue
			}
			for _, st := range supers {
				if mm, ok := tr.memberOf(st, m.name, m.desc); ok {
					m.forward = capitalize(m.name)
					m.forwardTh = mm.Thread
					// The override is how the runtime reaches the
					// method (Thread.start calls run): it uses the
					// member whenever the method runs.
					tr.noteOverride(name, m, st)
					break
				}
			}
		}
		for k := c; k != nil; k = k.super {
			for _, f := range k.fields {
				if !f.static && f.typ.isString() {
					c.needsZero = true
				}
			}
		}
	}
}

// noteOverride records, for the coverage table, that the method
// overrides the model member of type st (its own descriptor, or the
// member's bare name).
func (tr *translator) noteOverride(cls string, m *methodInfo, st string) {
	key := methodKey(cls, m.name, m.desc)
	if tr.uses[key] == nil {
		tr.uses[key] = map[string]bool{}
	}
	mk := m.name + m.desc
	if mt, ok := tr.packs.Types[st]; ok {
		if _, ok := mt.Members[mk]; !ok {
			mk = m.name
		}
	}
	tr.uses[key][st+"."+mk] = true
	m.forwardRef = st + "." + mk
}

// modelSupertypes lists the modelled (JDK and framework) types an
// application class is a subtype of, Object last.
func (tr *translator) modelSupertypes(c *classInfo) []string {
	seen := map[string]bool{}
	var out []string
	var addModel func(name string)
	addModel = func(name string) {
		if name == "" || seen[name] || tr.classes[name] != nil {
			return
		}
		seen[name] = true
		out = append(out, name)
		for _, s := range tr.supersOf(name) {
			addModel(s)
		}
	}
	var visit func(k *classInfo)
	visited := map[*classInfo]bool{}
	visit = func(k *classInfo) {
		for ; k != nil && !visited[k]; k = k.super {
			visited[k] = true
			if k.super == nil && !k.isInterface {
				addModel(k.superName)
			}
			for _, in := range k.interfaces {
				if ic := tr.classes[in]; ic != nil {
					visit(ic)
				} else {
					addModel(in)
				}
			}
		}
	}
	visit(c)
	if !seen["java/lang/Object"] {
		out = append(out, "java/lang/Object")
	}
	return out
}

// supersOf lists the direct supertypes of a modelled type: the model's
// own and, for a type in a dependency jar, the class file's.
func (tr *translator) supersOf(name string) []string {
	if s, ok := tr.supCache[name]; ok {
		return s
	}
	var out []string
	if mt, ok := tr.packs.Types[name]; ok {
		out = append(out, mt.Supers...)
	}
	if tr.m.App != nil {
		if e := tr.m.App.Classes[name]; e != nil && tr.classes[name] == nil {
			if e.Class.Super != "" {
				out = append(out, e.Class.Super)
			}
			out = append(out, e.Class.Interfaces...)
		}
	}
	tr.supCache[name] = out
	return out
}

// memberOn reports whether a model type lists a member itself.
// memberOf returns the model entry a type declares for a member.
func (tr *translator) memberOf(typ, name, desc string) (packs.ModelMember, bool) {
	mt, ok := tr.packs.Types[typ]
	if !ok {
		return packs.ModelMember{}, false
	}
	if mm, ok := mt.Members[name+desc]; ok {
		return mm, true
	}
	mm, ok := mt.Members[name]
	return mm, ok
}

func (tr *translator) memberOn(typ, name, desc string) bool {
	mt, ok := tr.packs.Types[typ]
	if !ok {
		return false
	}
	if _, ok := mt.Members[name+desc]; ok {
		return true
	}
	_, ok = mt.Members[name]
	return ok
}

// declareShells adds the application classes that the declarations of
// the requested classes mention (a supertype, a field's type, a
// parameter or result of any method, stubs included) and that were
// not requested. Go needs their types to compile the package. Such a
// class is emitted as a shell: its struct or interface with every
// method a stub. Using a shell's members from translated code is
// still an outside-closure diagnostic.
func (tr *translator) declareShells() {
	tr.shell = map[string]bool{}
	var queue []*classInfo
	for _, name := range tr.order {
		if tr.emit[name] {
			queue = append(queue, tr.classes[name])
		}
	}
	var visit func(t *jtype)
	add := func(name string) {
		c := tr.classes[name]
		if c == nil || tr.emit[name] || c.isAnnotation || c.tree == nil {
			return
		}
		// A nested class is declared with its top-level class's file,
		// but only it becomes a shell.
		tr.emit[name] = true
		tr.shell[name] = true
		queue = append(queue, c)
		for _, l := range tr.order {
			lc := tr.classes[l]
			if lc.isLocal && !tr.emit[l] && !lc.isAnnotation {
				for o := lc.outer; o != nil; o = o.outer {
					if o == c {
						tr.emit[l] = true
						tr.shell[l] = true
						break
					}
				}
			}
		}
	}
	visit = func(t *jtype) {
		if t == nil {
			return
		}
		switch t.k {
		case 'L':
			add(t.name)
		case '[':
			visit(t.elem)
		}
		for _, a := range t.args {
			visit(a)
		}
	}
	// A body can name a class the declarations do not: a catch
	// parameter, a cast, an instanceof, a local variable. Its type must
	// compile; using its members is diagnosed where it happens.
	for _, c := range queue {
		visitBody := func(n *frontend.Node) {
			if n == nil {
				return
			}
			n.Walk(func(x *frontend.Node) bool {
				if x.Type != "" {
					visit(parseType(x.Type))
				}
				return true
			})
		}
		for _, m := range c.methods {
			visitBody(m.tree)
		}
		for _, fi := range c.fields {
			visitBody(fi.tree)
		}
		for _, n := range c.inits {
			visitBody(n)
		}
		for _, n := range c.statics {
			visitBody(n)
		}
	}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c.super != nil {
			add(c.super.name)
		}
		for _, i := range c.interfaces {
			add(i)
		}
		if c.outer != nil && !c.isLocal {
			add(c.outer.name)
		}
		for _, f := range c.fields {
			visit(f.typ)
		}
		for _, m := range c.methods {
			for _, p := range m.params {
				visit(p)
			}
			visit(m.result)
		}
		for _, cp := range c.captures {
			visit(cp.typ)
		}
	}
}

// converted reports whether a class's members are being translated:
// it was requested, not merely declared as a shell.
func (tr *translator) converted(name string) bool { return tr.emit[name] && !tr.shell[name] }
