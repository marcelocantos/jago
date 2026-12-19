// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package rtgraph reads the runtime's source as a call graph: what each
// function calls or refers to, the marks it calls (rt/java's
// ProcessDefault and nondeterministic), and what of its host it reads.
// packs derives the process-default marks of the model from it
// (process_defaults.txt), and internal/closure holds what workflow code
// can reach in the runtime to it (TestWorkflowReachableCodeReadsNoHost).
// It is used by tests: it runs `go list` and type-checks from source.
package rtgraph

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/child"
)

// Module is the module the runtime lives in.
const Module = "github.com/marcelocantos/jago"

// The marks (rt/java): ProcessDefault for a process default, and
// nondeterministic for a clock, randomness or a wait, which the model
// refuses member by member.
const (
	ProcessDefault   = "rt/java.ProcessDefault"
	Nondeterministic = "rt/java.nondeterministic"
)

// OutsidePackages classifies every package outside the module the
// runtime uses, closed: a package not listed is reported (Unclassified)
// until it is classified. {"*"}: the package reads nothing of its host.
// A list: only the objects listed are pure, and every other object of
// the package reads the host (the environment, the file system, the
// clock, the network, randomness, the host's identity and
// configuration). nil: every object reads it.
var OutsidePackages = map[string][]string{
	"os": {"Exit", "Stdout", "Stderr", "File", "File.Close", "File.Write", "File.WriteString",
		"O_APPEND", "O_CREATE", "O_WRONLY", "O_TRUNC", "FileMode", "IsNotExist", "ErrNotExist", "PathError"},
	"runtime": {"Gosched", "AddCleanup", "KeepAlive", "Error", "Error.Error", "TypeAssertionError", "TypeAssertionError.Error"},
	// time: durations, calendar arithmetic and explicit zones are pure.
	// The clock, timers, the local zone, LoadLocation (ZONEINFO and the
	// system's zone files) and Parse (zone abbreviations resolve against
	// the local zone) read the host. Unix, UnixMilli and UnixMicro return
	// a time in the local zone: pure only when at once converted
	// (unixConversions).
	"time": {"Duration", "Duration.Hours", "Duration.Microseconds", "Duration.Milliseconds", "Duration.Minutes",
		"Duration.Nanoseconds", "Duration.Seconds", "Duration.String", "Duration.Truncate", "Duration.Round",
		"Nanosecond", "Microsecond", "Millisecond", "Second", "Minute", "Hour",
		"Month", "Month.String", "Weekday", "Weekday.String", "January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December",
		"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday",
		"Location", "Location.String", "UTC", "FixedZone", "Date", "Time", "Time.Add", "Time.AddDate", "Time.After",
		"Time.Before", "Time.Clock", "Time.Date", "Time.Day", "Time.Equal", "Time.Format", "Time.AppendFormat",
		"Time.Hour", "Time.In", "Time.IsZero", "Time.Location", "Time.Minute", "Time.Month", "Time.Nanosecond",
		"Time.Second", "Time.Sub", "Time.Truncate", "Time.UTC", "Time.Unix", "Time.UnixMilli", "Time.UnixMicro",
		"Time.UnixNano", "Time.Weekday", "Time.Year", "Time.YearDay", "Time.Zone", "Time.ZoneBounds", "Time.Compare",
		"Time.String", "Time.ISOWeek", "Time.IsDST", "Timer", "Timer.Stop", "ParseDuration", "RFC3339", "RFC3339Nano",
		"DateTime", "DateOnly", "TimeOnly", "Layout", "ANSIC", "RFC1123", "RFC1123Z", "Kitchen", "Stamp"},
	"fmt": {"Errorf", "Fprint", "Fprintf", "Fprintln", "Sprint", "Sprintf", "Sprintln", "Stringer", "Stringer.String",
		"Append", "Appendf", "Formatter", "State", "Sscan", "Sscanf"},
	// context: values and cancellation are pure; a timeout or deadline
	// reads the clock.
	"context": {"Context", "Context.Done", "Context.Err", "Context.Value", "Background", "TODO", "Canceled",
		"DeadlineExceeded", "CancelFunc", "WithCancel", "WithValue", "Cause", "WithoutCancel"},
	// sync: locks, once, maps and conditions synchronise; a Pool hands
	// back whatever the garbage collector left it, so Get reads the host.
	"sync": {"Mutex", "Mutex.Lock", "Mutex.Unlock", "Mutex.TryLock", "RWMutex", "RWMutex.Lock", "RWMutex.Unlock",
		"RWMutex.RLock", "RWMutex.RUnlock", "Once", "Once.Do", "OnceFunc", "OnceValue", "OnceValues", "WaitGroup",
		"WaitGroup.Add", "WaitGroup.Done", "WaitGroup.Wait", "Map", "Map.Load", "Map.Store", "Map.LoadOrStore",
		"Map.LoadAndDelete", "Map.Delete", "Map.Swap", "Map.Range", "Map.CompareAndSwap", "Cond", "NewCond",
		"Cond.Wait", "Cond.Signal", "Cond.Broadcast", "Locker"},
	// reflect: types and values are pure. An address (Value.Pointer,
	// UnsafeAddr) differs between processes; a reflective call or a
	// made function runs code the graph does not see.
	"reflect": {"Type", "Value", "Kind", "TypeOf", "TypeFor", "ValueOf", "Zero", "New", "PointerTo", "MakeSlice",
		"Copy", "DeepEqual", "StructField", "Method",
		"Invalid", "Bool", "Int", "Int8", "Int16", "Int32", "Int64", "Uint", "Uint8", "Uint16", "Uint32", "Uint64",
		"Uintptr", "Float32", "Float64", "Complex64", "Complex128", "Array", "Chan", "Func", "Interface", "Map",
		"Pointer", "Ptr", "Slice", "String", "Struct", "UnsafePointer",
		"Type.Comparable", "Type.Elem", "Type.Field", "Type.Implements", "Type.Kind", "Type.Name", "Type.NumField",
		"Type.NumIn", "Type.NumOut", "Type.Out", "Type.In", "Type.String", "Type.PkgPath", "Type.Key", "Type.Len",
		"Type.AssignableTo", "Type.ConvertibleTo",
		"Value.Bool", "Value.Cap", "Value.Convert", "Value.Elem", "Value.Field", "Value.FieldByName", "Value.Float",
		"Value.Index", "Value.Int", "Value.Interface", "Value.IsNil", "Value.IsValid", "Value.IsZero", "Value.Kind",
		"Value.Len", "Value.Set", "Value.Slice", "Value.String", "Value.Type", "Value.Uint", "Value.CanInterface",
		"Value.CanSet", "Value.NumField", "Value.MapKeys", "Value.MapIndex", "Value.SetMapIndex"},
	// weak: a weak pointer's target is there or not as the garbage
	// collector decides, so Value reads the host.
	"weak":        {"Pointer", "Make"},
	"crypto/rand": nil, "math/rand/v2": nil, "math/rand": nil,
	"net": nil, "net/http": nil, "crypto/tls": nil, "google.golang.org/grpc": nil,
	"github.com/jackc/pgx/v5/pgconn": nil, "github.com/jackc/pgx/v5/pgproto3": nil,
	"go.temporal.io/sdk/client": {"HistoryFromJSON", "HistoryJSONOptions", "Client", "Options",
		"StartWorkflowOptions", "ConnectionOptions"},
	"go.temporal.io/sdk/worker": {"Options", "ReplayWorkflowHistoryOptions", "WorkflowReplayerOptions",
		"WorkflowRegistry.RegisterWorkflowWithOptions", "ActivityRegistry.RegisterActivityWithOptions",
		"NewWorkflowReplayerWithOptions", "WorkflowReplayer", "WorkflowReplayer.ReplayWorkflowHistoryWithOptions", "Worker"},
	// path/filepath: the lexical functions are pure. Abs reads the working
	// directory, and the walking and globbing functions read the file
	// system, so only what is listed is pure.
	"path/filepath": {"Join", "IsAbs"},
	// Pure: values, encodings, algorithms, synchronisation, and the
	// Temporal API types and workflow API, whose values come from the
	// history.
	"bufio": {"*"}, "bytes": {"*"}, "cmp": {"*"}, "container/list": {"*"}, "crypto/md5": {"*"},
	"crypto/pbkdf2": {"*"}, "crypto/sha1": {"*"}, "crypto/sha256": {"*"}, "crypto/subtle": {"*"},
	"encoding/base64": {"*"}, "encoding/binary": {"*"}, "encoding/hex": {"*"}, "encoding/json": {"*"},
	"errors": {"*"}, "hash": {"*"}, "html": {"*"}, "io": {"*"}, "io/fs": {"*"}, "iter": {"*"}, "maps": {"*"},
	"math": {"*"}, "math/big": {"*"}, "math/bits": {"*"}, "net/textproto": {"*"}, "net/url": {"*"}, "path": {"*"},
	"regexp": {"*"}, "slices": {"*"}, "sort": {"*"}, "strconv": {"*"}, "strings": {"*"},
	"sync/atomic": {"*"}, "unicode": {"*"}, "unicode/utf16": {"*"}, "unicode/utf8": {"*"},
	"unsafe":                     {"*"},
	"golang.org/x/crypto/argon2": {"*"}, "golang.org/x/crypto/md4": {"*"}, "golang.org/x/crypto/scrypt": {"*"},
	"google.golang.org/protobuf/encoding/protojson": {"*"},
	"google.golang.org/protobuf/proto":              {"*"}, "google.golang.org/protobuf/reflect/protoreflect": {"*"},
	"google.golang.org/protobuf/types/known/durationpb": {"*"}, "go.temporal.io/api/command/v1": {"*"},
	"go.temporal.io/api/common/v1": {"*"}, "go.temporal.io/api/enums/v1": {"*"}, "go.temporal.io/api/failure/v1": {"*"},
	"go.temporal.io/api/history/v1": {"*"}, "go.temporal.io/api/taskqueue/v1": {"*"},
	"go.temporal.io/api/workflowservice/v1": {"*"},
	"go.temporal.io/sdk/activity":           {"*"}, "go.temporal.io/sdk/converter": {"*"}, "go.temporal.io/sdk/interceptor": {"*"},
	"go.temporal.io/sdk/internal": {"*"}, "go.temporal.io/sdk/internal/common/converter": {"*"},
	"go.temporal.io/sdk/internal/common/workflowcontext": {"*"}, "go.temporal.io/sdk/temporal": {"*"},
	"go.temporal.io/sdk/workflow": {"*"},
}

// Sinks are functions whose reads go only to output, which workflow code
// does not read back: what they read neither marks the members reaching
// them nor needs a mark of its own. Each says why.
var Sinks = map[string]string{
	"rt/log.Logger.Log": "writes a log line: the process id, the configuration and its arguments' strings go to the output, and a replay-aware logger writes nothing while replaying",
}

// WorkflowPackages are the runtime packages whose values workflow code
// can hold: an interface call reaches implementations in these only.
// Every other package's values come from members the workflow profile
// refuses (JDBC, the web, security, transactions);
// TestWorkflowReachableCodeReadsNoHost checks that nothing open to
// workflow code reaches outside them.
var WorkflowPackages = map[string]bool{"rt/java": true, "rt/log": true, "rt/temporal": true, "rt/temporal/slice": true, "rt/json": true}

// unixConversions are the Time methods that make a time.Unix result
// independent of the local zone it is returned in.
var unixConversions = []string{"UTC", "In", "Unix", "UnixMilli", "UnixMicro", "UnixNano", "Sub", "Before", "After", "Equal", "Compare", "IsZero"}

// Code is the runtime type-checked from source: the packages asked for
// and every package of the module they import.
type Code struct {
	fset *token.FileSet
	pkgs []*pkg
}

type pkg struct {
	path  string // module-relative ("rt/java")
	types *types.Package
	files []*ast.File
	info  *types.Info
}

// Load type-checks the module-relative packages paths and the module's
// packages they import, from root (the module's directory).
func Load(root string, paths []string) (*Code, error) {
	args := []string{"list", "-export", "-deps", "-json=ImportPath,Dir,GoFiles,Export"}
	for _, p := range paths {
		args = append(args, Module+"/"+p)
	}
	cmd := child.Command("go", args...)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %v\n%s", err, stderr.String())
	}
	type listed struct {
		ImportPath, Dir, Export string
		GoFiles                 []string
	}
	exports := map[string]string{}
	var ours []listed
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var l listed
		if err := dec.Decode(&l); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		exports[l.ImportPath] = l.Export
		if strings.HasPrefix(l.ImportPath, Module+"/") {
			ours = append(ours, l)
		}
	}
	c := &Code{fset: token.NewFileSet()}
	imp := importer.ForCompiler(c.fset, "gc", func(path string) (io.ReadCloser, error) {
		f, ok := exports[path]
		if !ok || f == "" {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(f)
	})
	for _, l := range ours {
		p := &pkg{path: strings.TrimPrefix(l.ImportPath, Module+"/"),
			info: &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}}
		for _, name := range l.GoFiles {
			f, err := parser.ParseFile(c.fset, filepath.Join(l.Dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				return nil, err
			}
			p.files = append(p.files, f)
		}
		conf := types.Config{Importer: imp.(types.ImporterFrom), Error: func(error) {}}
		if p.types, err = conf.Check(l.ImportPath, c.fset, p.files, p.info); err != nil {
			return nil, fmt.Errorf("type-checking %s: %v", l.ImportPath, err)
		}
		c.pkgs = append(c.pkgs, p)
	}
	return c, nil
}

// Key names a function, method or package variable of the module
// ("rt/java.Date.ToString", "rt/java.defaultZone"), or "" for one outside
// it or an interface method.
func Key(o types.Object) string {
	if f, ok := o.(*types.Func); ok {
		o = f.Origin()
	}
	if o.Pkg() == nil || !strings.HasPrefix(o.Pkg().Path(), Module+"/") {
		return ""
	}
	path := strings.TrimPrefix(o.Pkg().Path(), Module+"/")
	if f, ok := o.(*types.Func); ok {
		if r := f.Type().(*types.Signature).Recv(); r != nil {
			if types.IsInterface(r.Type()) {
				return ""
			}
			n := namedOf(r.Type())
			if n == nil {
				return ""
			}
			return path + "." + n.Obj().Name() + "." + f.Name()
		}
	}
	return path + "." + o.Name()
}

func namedOf(t types.Type) *types.Named {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, _ := t.(*types.Named)
	return n
}

func outsideName(o types.Object) (pkg, name string) {
	pkg, name = o.Pkg().Path(), o.Name()
	if f, ok := o.(*types.Func); ok {
		if r := f.Type().(*types.Signature).Recv(); r != nil {
			if n := namedOf(r.Type()); n != nil {
				name = n.Obj().Name() + "." + name
			}
		}
	}
	return pkg, name
}

// Graph is the runtime's call graph, its marks and its host reads.
type Graph struct {
	// Edges: each function (or variable initialiser) to the functions
	// and variables it calls or refers to statically.
	Edges map[string]map[string]bool
	// Dynamic: each function to every implementation, in
	// WorkflowPackages, of an interface method it calls.
	Dynamic map[string]map[string]bool
	// Marks: what each function told ProcessDefault it reads; "" for a
	// call of nondeterministic.
	Marks map[string]map[string]bool
	// Host: what of its host each function or variable initialiser reads
	// directly ("os.Getenv").
	Host map[string][]string
	// Unclassified: objects outside the module whose package
	// OutsidePackages does not list.
	Unclassified map[string]bool
	// Vars are the package variables with initialisers.
	Vars map[string]bool
}

// Graph builds the graph.
func (c *Code) Graph() *Graph {
	g := &Graph{Edges: map[string]map[string]bool{}, Dynamic: map[string]map[string]bool{},
		Marks: map[string]map[string]bool{}, Host: map[string][]string{}, Unclassified: map[string]bool{}, Vars: map[string]bool{}}
	var named []*types.Named
	for _, p := range c.pkgs {
		if !WorkflowPackages[p.path] {
			continue
		}
		for _, name := range p.types.Scope().Names() {
			if tn, ok := p.types.Scope().Lookup(name).(*types.TypeName); ok {
				if n, ok := tn.Type().(*types.Named); ok && !types.IsInterface(n) {
					named = append(named, n)
				}
			}
		}
	}
	impls := map[*types.Func][]string{}
	implementations := func(m *types.Func) []string {
		if keys, ok := impls[m]; ok {
			return keys
		}
		iface, _ := m.Type().(*types.Signature).Recv().Type().Underlying().(*types.Interface)
		var keys []string
		for _, n := range named {
			if iface == nil {
				break
			}
			for _, t := range []types.Type{n, types.NewPointer(n)} {
				if !types.Implements(t, iface) {
					continue
				}
				if obj, _, _ := types.LookupFieldOrMethod(t, true, m.Pkg(), m.Name()); obj != nil {
					if f, ok := obj.(*types.Func); ok {
						if k := Key(f); k != "" {
							keys = append(keys, k)
						}
					}
				}
				break
			}
		}
		impls[m] = keys
		return keys
	}
	for _, p := range c.pkgs {
		for _, f := range p.files {
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					fn, _ := p.info.Defs[d.Name].(*types.Func)
					if fn == nil || d.Body == nil {
						continue
					}
					key := Key(fn)
					if d.Name.Name == "init" {
						key = p.path + ".init"
					}
					if key != "" && key != ProcessDefault {
						g.scan(p, key, d.Body, implementations)
					}
				case *ast.GenDecl:
					if d.Tok != token.VAR {
						continue
					}
					for _, spec := range d.Specs {
						vs := spec.(*ast.ValueSpec)
						for _, name := range vs.Names {
							if o := p.info.Defs[name]; o != nil && len(vs.Values) > 0 {
								k := Key(o)
								g.Vars[k] = true
								for _, v := range vs.Values {
									g.scan(p, k, v, implementations)
								}
							}
						}
					}
				}
			}
		}
	}
	return g
}

func (g *Graph) scan(p *pkg, key string, body ast.Node, implementations func(*types.Func) []string) {
	add := func(m map[string]map[string]bool, k, v string) {
		if m[k] == nil {
			m[k] = map[string]bool{}
		}
		m[k][v] = true
	}
	var stack []ast.Node
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		parent := func(up int) ast.Node {
			if len(stack) > up {
				return stack[len(stack)-1-up]
			}
			return nil
		}
		stack = append(stack, n)
		switch n := n.(type) {
		case *ast.CallExpr:
			switch calleeKey(p.info, n.Fun) {
			case ProcessDefault:
				what := "a process default"
				if len(n.Args) == 1 {
					if lit, ok := n.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						what, _ = strconv.Unquote(lit.Value)
					}
				}
				add(g.Marks, key, what)
			case Nondeterministic:
				add(g.Marks, key, "")
			}
		case *ast.Ident:
			o := p.info.Uses[n]
			if o == nil || o.Pkg() == nil {
				return true
			}
			if v, ok := o.(*types.Var); ok && v.Parent() != v.Pkg().Scope() {
				return true // a local, a parameter or a field
			}
			if k := Key(o); k != "" {
				if k != ProcessDefault && k != Nondeterministic {
					add(g.Edges, key, k)
				}
				return true
			}
			if f, ok := o.(*types.Func); ok && strings.HasPrefix(f.Pkg().Path(), Module+"/") {
				for _, impl := range implementations(f) {
					add(g.Dynamic, key, impl)
				}
				return true
			}
			if strings.HasPrefix(o.Pkg().Path(), Module+"/") {
				return true
			}
			if _, ok := o.(*types.TypeName); ok {
				return true // naming a type reads nothing
			}
			pkgPath, name := outsideName(o)
			pure, listed := OutsidePackages[pkgPath]
			switch {
			case !listed:
				g.Unclassified[pkgPath+"."+name] = true
			case len(pure) == 1 && pure[0] == "*":
			case pkgPath == "time" && (name == "Unix" || name == "UnixMilli" || name == "UnixMicro"):
				// time.Unix(...).UTC(): the selector, the call, then the
				// conversion's selector.
				// parent(0) is the identifier, parent(1) its selector.
				if call, ok := parent(2).(*ast.CallExpr); ok {
					if sel, ok := parent(3).(*ast.SelectorExpr); ok && sel.X == call && slices.Contains(unixConversions, sel.Sel.Name) {
						return true
					}
				}
				g.Host[key] = append(g.Host[key], "time."+name+" (a time in the local zone)")
			case !slices.Contains(pure, name):
				g.Host[key] = append(g.Host[key], pkgPath+"."+name)
			}
		}
		return true
	})
}

func calleeKey(info *types.Info, fun ast.Expr) string {
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		return ""
	}
	if obj, ok := info.Uses[id].(*types.Func); ok {
		return Key(obj)
	}
	return ""
}

// Readers derives what process defaults each function reads: what it
// told ProcessDefault, and what every function it calls or refers to
// statically reads. Interface calls are not followed: Go's interfaces
// are structural, and every String.split would read what some
// toString reads. Their reads are held at run time instead:
// TestWorkflowReachableCodeReadsNoHost follows them and requires each
// host read they reach to carry the mark, which fails by name on a
// workflow thread. Sinks are functions whose reads go only to output (a
// log line), which workflow code does not read back: their reads do not
// propagate.
func (g *Graph) Readers(sinks map[string]string) map[string]map[string]bool {
	reads := map[string]map[string]bool{}
	add := func(k, w string) bool {
		if reads[k][w] {
			return false
		}
		if reads[k] == nil {
			reads[k] = map[string]bool{}
		}
		reads[k][w] = true
		return true
	}
	for k, ws := range g.Marks {
		for w := range ws {
			if w != "" {
				add(k, w)
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for k, cs := range g.Edges {
			for c := range cs {
				if _, sink := sinks[c]; sink || g.Vars[c] {
					// A variable's initialiser ran at start-up; reading
					// the variable does not run it again.
					continue
				}
				for w := range reads[c] {
					if add(k, w) {
						changed = true
					}
				}
			}
		}
	}
	for k := range sinks {
		delete(reads, k)
	}
	return reads
}

// HostVars are the package variables set from the host: their
// initialisers read it, directly or through an unmarked function.
func (g *Graph) HostVars() map[string]bool {
	hostVar := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for k := range g.Vars {
			if hostVar[k] {
				continue
			}
			host := len(g.Host[k]) > 0
			for c := range g.Edges[k] {
				if (hostVar[c] || len(g.Host[c]) > 0) && len(g.Marks[c]) == 0 {
					host = true
				}
			}
			if host {
				hostVar[k] = true
				changed = true
			}
		}
	}
	return hostVar
}
