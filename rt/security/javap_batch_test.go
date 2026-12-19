// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
)

// javapParseGen is part of the disk-cache key. Bump it when parseClass
// changes, so a new parser cannot read a chunk the old one wrote.
const javapParseGen = "modelprobe-javap-3"

// javapBatch is how many classes share one JVM. Measured on JDK 21:
// 359 classes in one process returned in 0.56s; one class per process
// was 0.34s each. The command line stays well under ARG_MAX.
const javapBatch = 300

// javapProcsPerBoot is the most JVM processes one boot may start.
// Boot 4.2 on 2026-12-16 started 159 one-class processes (101s) and
// 17 after batching. The bound is the batched shape plus headroom for
// another line's JDK lookups, not a wall-clock budget.
const javapProcsPerBoot = 40

// load fetches and installs names. install order is names' order.
func (c *classFiles) load(names []string) {
	c.fetch(names)
	for _, n := range names {
		c.install(n)
	}
}

// fetch runs one javap for every name that is not already known.
// It does not install: the inner-name map changes only in install,
// which get calls in the walk's own order. A name javap does not
// print is stored as an empty chunk, not as a disk entry.
func (c *classFiles) fetch(names []string) {
	var need []string
	for _, n := range dedupeNames(names) {
		if _, ok := c.cache[n]; ok || c.have[n] {
			continue
		}
		if chunk, ok := c.diskChunk(n); ok {
			c.pending[n] = chunk
			c.have[n] = true
			c.diskHits++
			continue
		}
		need = append(need, n)
	}
	for len(need) > 0 {
		n := javapBatch
		if n > len(need) {
			n = len(need)
		}
		c.fetchOne(need[:n])
		need = need[n:]
	}
}

func (c *classFiles) fetchOne(names []string) {
	javap, err := jdk.Tool("javap")
	if err != nil {
		c.t.Fatal(err)
	}
	// The reader exits after one batch. Avoid optimizing its JVM for long runs.
	args := []string{"-J-XX:TieredStopAtLevel=1", "-J-Duser.language=en", "-J-Duser.country=US", "-p", "-s", "-cp", strings.Join(c.cp, string(os.PathListSeparator))}
	for _, n := range names {
		args = append(args, strings.ReplaceAll(n, "/", "."))
	}
	cmd := child.Command(javap, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	start := time.Now()
	stdout, err := cmd.Output()
	c.javapSec += time.Since(start).Seconds()
	c.procs++
	// JDK 21 reports the last lookup's status. Accept exit 1 only
	// with a named miss for that lookup. Check every result below.
	if err != nil {
		miss := "Error: class not found: " + args[len(args)-1]
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 ||
			!strings.Contains("\n"+stderr.String()+"\n", "\n"+miss+"\n") {
			c.t.Fatalf("javap: %v: %s", err, firstLine(stderr.String()))
		}
	}
	assigned, parseErr := assignChunks(names, string(stdout), stderr.String())
	if parseErr != nil {
		c.t.Fatal(parseErr)
	}
	for _, n := range names {
		c.pending[n] = assigned[n]
		c.have[n] = true
	}
}

// install applies inner-name mentions in walk order. Never persist a miss.
func (c *classFiles) install(internal string) *classInfo {
	if ci, ok := c.cache[internal]; ok {
		return ci
	}
	if !c.have[internal] {
		c.fetch([]string{internal})
	}
	chunk := c.pending[internal]
	ci, inners := parseClass(internal, chunk)
	for _, kv := range inners {
		if _, ok := c.inner[kv[0]]; !ok {
			c.inner[kv[0]] = kv[1]
		}
	}
	c.cache[internal] = ci
	if ci != nil {
		c.loaded++
		c.storeChunk(internal, chunk)
	}
	return ci
}

// warm fetches the classes a boot walks, and their supertypes, before
// the walk. Application classes stay in the waves they already had.
// JDK classes those waves name used to be one process each, later,
// when get asked (15 to 19 of the processes a boot started). They are
// fetched in their own batches. A JDK class's own method descriptors
// are not followed: that closure is the whole platform, and each wave
// of it was another JVM (16 processes for four fixture classes).
// Sixteen waves is a prefetch bound, not a result bound; anything left
// is fetched when get asks.
func (c *classFiles) warm(roots []string) {
	wave := dedupeNames(roots)
	visited := map[string]bool{}
	var platform []string
	note := func(name string, into *[]string) {
		if name == "" || visited[name] {
			return
		}
		*into = append(*into, name)
	}
	for depth := 0; depth < 16 && len(wave) > 0; depth++ {
		var ask []string
		for _, n := range wave {
			if !prefetchable(n) {
				continue
			}
			ask = append(ask, n)
			ask = append(ask, superCandidates(strings.ReplaceAll(n, "/", "."))...)
		}
		c.fetch(ask)
		var next []string
		progress := false
		for _, n := range wave {
			if visited[n] {
				continue
			}
			visited[n] = true
			progress = true
			if !prefetchable(n) {
				continue
			}
			ci, _ := parseClass(n, c.pending[n])
			if ci == nil {
				continue
			}
			for _, s := range ci.supers {
				raw, _ := splitSuper(s)
				for _, cand := range superCandidates(strings.ReplaceAll(raw, "$", ".")) {
					if platformClass(cand) {
						note(cand, &platform)
						continue
					}
					if prefetchable(cand) {
						note(cand, &next)
					}
				}
			}
			for _, m := range ci.members {
				for _, t := range descriptorTypes(m.descriptor) {
					if platformClass(t) {
						note(t, &platform)
						continue
					}
					if prefetchable(t) {
						note(t, &next)
					}
				}
			}
		}
		if !progress {
			break
		}
		wave = dedupeNames(next)
	}
	// Supers only. Two rounds cover a class and the interfaces it
	// implements; a third is headroom. Method descriptors stay out.
	for round := 0; round < 3 && len(platform) > 0; round++ {
		ask := dedupeNames(platform)
		platform = nil
		var need []string
		for _, n := range ask {
			if n == "" || visited[n] {
				continue
			}
			need = append(need, n)
		}
		if len(need) == 0 {
			break
		}
		c.fetch(need)
		for _, n := range need {
			if visited[n] {
				continue
			}
			visited[n] = true
			ci, _ := parseClass(n, c.pending[n])
			if ci == nil {
				continue
			}
			for _, s := range ci.supers {
				raw, _ := splitSuper(s)
				for _, cand := range superCandidates(strings.ReplaceAll(raw, "$", ".")) {
					note(cand, &platform)
				}
			}
		}
	}
}

func prefetchable(internal string) bool {
	return internal != "" && !platformClass(internal)
}

func platformClass(internal string) bool {
	switch {
	case strings.HasPrefix(internal, "java/"),
		strings.HasPrefix(internal, "javax/"),
		strings.HasPrefix(internal, "jdk/"),
		strings.HasPrefix(internal, "sun/"):
		return true
	}
	return false
}

// superCandidates lists the spellings toInternal tries, then its
// fallback. The fallback equals the first spelling for a class that
// is not nested.
func superCandidates(src string) []string {
	parts := strings.Split(src, ".")
	seen := map[string]bool{}
	var names []string
	add := func(n string) {
		if n == "" || seen[n] {
			return
		}
		seen[n] = true
		names = append(names, n)
	}
	for i := len(parts) - 1; i > 0; i-- {
		add(strings.Join(parts[:i], "/") + "/" + strings.Join(parts[i:], "$"))
	}
	add(strings.ReplaceAll(src, ".", "/"))
	return names
}

// splitSuper returns a supertype's raw name and the type arguments of
// its own last <...> group. The raw name still has nested arguments
// stripped.
func splitSuper(s string) (raw, args string) {
	raw = s
	if strings.HasSuffix(s, ">") {
		depth := 0
		for i := len(s) - 1; i >= 0; i-- {
			if s[i] == '>' {
				depth++
			} else if s[i] == '<' {
				depth--
				if depth == 0 {
					raw, args = s[:i], s[i+1:len(s)-1]
					break
				}
			}
		}
	}
	return stripGenerics(raw), args
}

func descriptorTypes(desc string) []string {
	var out []string
	for i := 0; i < len(desc); i++ {
		if desc[i] != 'L' {
			continue
		}
		j := strings.IndexByte(desc[i:], ';')
		if j < 0 {
			break
		}
		out = append(out, desc[i+1:i+j])
		i += j
	}
	return out
}

func dedupeNames(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// parseClass reads one class's javap -p -s text. The member loop is the
// one-class parser: public and protected members only, descriptor line
// required, constructor names folded to <init>. inners is every nested
// use, in the order the text mentions them, including when the header
// names a different class and the result is nil.
func parseClass(internal, out string) (*classInfo, [][2]string) {
	ci := &classInfo{name: internal}
	var inners [][2]string
	lines := strings.Split(out, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		for _, m := range innerUse.FindAllStringSubmatch(line, -1) {
			outer := strings.ReplaceAll(m[1], ".", "/")
			inners = append(inners, [2]string{outer + "$" + m[2], m[0]})
		}
		switch {
		case strings.HasPrefix(line, "Compiled from"), line == "", line == "}":
		case ci.header == "":
			ci.header = strings.TrimSuffix(line, " {")
			ci.isAbstract = strings.Contains(" "+ci.header, " abstract ")
			ci.isIface = strings.Contains(" "+ci.header, " interface ")
			parseHeader(ci)
		case strings.HasPrefix(line, "descriptor:"):
		default:
			decl := strings.TrimSuffix(line, ";")
			if i+1 >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[i+1]), "descriptor:") {
				continue
			}
			desc := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i+1]), "descriptor:"))
			i++
			if !strings.HasPrefix(decl, "public ") && !strings.HasPrefix(decl, "protected ") {
				continue
			}
			mb := member{decl: decl, descriptor: desc, static: strings.Contains(" "+decl, " static ")}
			head, _, isMethod := strings.Cut(decl, "(")
			if !isMethod {
				mb.field = true
				fs := strings.Fields(decl)
				mb.name = fs[len(fs)-1]
			} else {
				fs := strings.Fields(head)
				name := fs[len(fs)-1]
				if strings.ReplaceAll(name, ".", "/") == internal || strings.HasSuffix(strings.ReplaceAll(name, ".", "/"), "/"+lastName(internal)) || name == strings.ReplaceAll(internal, "/", ".") {
					mb.ctor, mb.name = true, "<init>"
				} else {
					mb.name = name
				}
			}
			ci.members = append(ci.members, mb)
		}
	}
	if declaredClass(ci.header) != strings.ReplaceAll(internal, "/", ".") {
		return nil, inners
	}
	return ci, inners
}

// The first name after the declaration keyword owns the members.
// A superclass or type argument can also occur in the header.
func declaredClass(header string) string {
	fields := strings.Fields(header)
	for i, word := range fields {
		switch word {
		case "class", "interface", "enum", "@interface":
			if i+1 < len(fields) {
				name, _, _ := strings.Cut(fields[i+1], "<")
				return name
			}
		}
	}
	return ""
}

// assignChunks requires a complete declaration or an explicit miss for
// every lookup. SourceFile ("Compiled from ...") is optional with -g:none.
// A mixed batch can return exit 0 despite diagnostics on stderr.
func assignChunks(requested []string, stdout, stderr string) (map[string]string, error) {
	byName := map[string]string{}
	remaining := map[string]int{}
	for line := range strings.Lines(stderr) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, ok := strings.CutPrefix(line, "Error: class not found: ")
		if !ok || name == "" {
			return nil, fmt.Errorf("javap: %s", line)
		}
		byName[name] = ""
		remaining[name]++
	}
	for rest := strings.TrimSpace(stdout); rest != ""; {
		chunk, tail, ok := strings.Cut(rest, "\n}")
		if !ok {
			return nil, fmt.Errorf("javap: incomplete output at %q", firstLine(rest))
		}
		rest = strings.TrimSpace(tail)
		if strings.HasPrefix(chunk, "Compiled from ") {
			_, chunk, _ = strings.Cut(chunk, "\n")
		}
		header, _, _ := strings.Cut(chunk, "\n")
		name := declaredClass(header)
		if name == "" || !strings.HasSuffix(header, " {") {
			return nil, fmt.Errorf("javap: unexpected declaration %q", header)
		}
		chunk += "\n}"
		if previous, seen := byName[name]; seen && previous != chunk {
			return nil, fmt.Errorf("javap: conflicting results for %q", name)
		}
		byName[name] = chunk
		remaining[name]++
	}

	out := map[string]string{}
	for _, n := range requested {
		name := strings.ReplaceAll(n, "/", ".")
		if remaining[name] > 0 {
			remaining[name]--
			out[n] = byName[name]
			continue
		}
		// javap also tries nested spellings. A source name that
		// resolved to a different binary name is a miss for this
		// spelling. toInternal tries the binary spelling separately.
		for candidate := name; ; {
			i := strings.LastIndexByte(candidate, '.')
			if i < 0 {
				return nil, fmt.Errorf("javap: no result for %q", name)
			}
			candidate = candidate[:i] + "$" + candidate[i+1:]
			if remaining[candidate] > 0 && byName[candidate] != "" {
				remaining[candidate]--
				out[n] = ""
				break
			}
		}
	}
	for name, count := range remaining {
		if count != 0 {
			return nil, fmt.Errorf("javap: %d unexpected results for %q", count, name)
		}
	}
	return out, nil
}

func (c *classFiles) classBytes(internal string) ([]byte, bool) {
	rel := filepath.ToSlash(internal + ".class")
	c.indexJars()
	for _, entry := range c.cp {
		st, err := os.Stat(entry)
		if err != nil {
			continue
		}
		if st.IsDir() {
			b, err := os.ReadFile(filepath.Join(entry, filepath.FromSlash(rel)))
			if err == nil {
				return b, true
			}
			continue
		}
		if c.jarEntry[rel] == entry {
			return readZipFile(c.jarIndex[rel])
		}
	}
	return nil, false
}

func (c *classFiles) indexJars() {
	if c.jarsReady {
		return
	}
	c.jarsReady = true
	c.jarIndex = map[string]*zip.File{}
	c.jarEntry = map[string]string{}
	for _, entry := range c.cp {
		st, err := os.Stat(entry)
		if err != nil || st.IsDir() {
			continue
		}
		if !strings.HasSuffix(entry, ".jar") && !strings.HasSuffix(entry, ".zip") {
			continue
		}
		r, err := zip.OpenReader(entry)
		if err != nil {
			continue
		}
		c.t.Cleanup(func() {
			if err := r.Close(); err != nil {
				c.t.Errorf("close %s: %v", entry, err)
			}
		})
		for _, f := range r.File {
			name := filepath.ToSlash(f.Name)
			if _, ok := c.jarIndex[name]; ok {
				continue
			}
			c.jarIndex[name] = f
			c.jarEntry[name] = entry
		}
	}
}

func readZipFile(f *zip.File) ([]byte, bool) {
	if f == nil {
		return nil, false
	}
	r, err := f.Open()
	if err != nil {
		return nil, false
	}
	defer r.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, false
	}
	return b, true
}

func (c *classFiles) javapID() string {
	if c.toolID != "" {
		return c.toolID
	}
	path, err := jdk.Tool("javap")
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	c.toolID = hex.EncodeToString(h.Sum(nil))
	return c.toolID
}

func (c *classFiles) cacheFile(classHash string) (string, bool) {
	root := c.cacheRoot
	if root == "" {
		u, err := os.UserCacheDir()
		if err != nil {
			return "", false
		}
		root = filepath.Join(u, "jago", "javap")
		c.cacheRoot = root
	}
	id := c.javapID()
	if id == "" || classHash == "" {
		return "", false
	}
	sum := sha256.Sum256([]byte(id + "\n" + javapParseGen + "\n-p -s\n" + classHash))
	return filepath.Join(root, hex.EncodeToString(sum[:])), true
}

func (c *classFiles) diskChunk(internal string) (string, bool) {
	b, ok := c.classBytes(internal)
	if !ok {
		return "", false
	}
	sum := sha256.Sum256(b)
	path, ok := c.cacheFile(hex.EncodeToString(sum[:]))
	if !ok {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return "", false
	}
	checksum, chunk, ok := bytes.Cut(data, []byte("\n"))
	digest := sha256.Sum256(chunk)
	if !ok || string(checksum) != hex.EncodeToString(digest[:]) {
		return "", false
	}
	ci, _ := parseClass(internal, string(chunk))
	if ci == nil {
		return "", false
	}
	return string(chunk), true
}

func (c *classFiles) storeChunk(internal, chunk string) {
	if chunk == "" {
		return
	}
	b, ok := c.classBytes(internal)
	if !ok {
		return
	}
	sum := sha256.Sum256(b)
	path, ok := c.cacheFile(hex.EncodeToString(sum[:]))
	if !ok {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		c.t.Logf("javap cache: %v", err)
		return
	}
	// Multiple gates can populate the same cache concurrently. Each
	// rename publishes only bytes already closed by this writer.
	tmp, err := os.CreateTemp(filepath.Dir(path), "javap-*")
	if err != nil {
		c.t.Logf("javap cache: %v", err)
		return
	}
	defer os.Remove(tmp.Name())
	_, err = fmt.Fprintf(tmp, "%x\n%s", sha256.Sum256([]byte(chunk)), chunk)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		c.t.Logf("javap cache: %v", err)
	}
}

func TestJavapRequiresEvidence(t *testing.T) {
	const nested = "public class demo.Outer$Inner {\n}"
	names := []string{"demo/Outer/Inner", "demo/Outer$Inner"}
	if _, err := assignChunks(names, nested, ""); err == nil {
		t.Error("one declaration satisfied two lookups")
	}
	got, err := assignChunks(names, nested+"\n"+nested, "")
	if err != nil || got[names[0]] != "" || got[names[1]] != nested {
		t.Fatalf("nested aliases: %v, %v", got, err)
	}
	const valid = "public class demo.Ping {\n}"
	for _, tc := range []struct{ stdout, stderr string }{
		{"", ""},
		{valid, "Error: cannot read class file"},
		{valid, "Error: class not found: demo.Ping"},
		{"public class demo.Ping {", ""},
		{"public class demo.Child extends demo.Ping {\n}", ""},
	} {
		if _, err := assignChunks([]string{"demo/Ping"}, tc.stdout, tc.stderr); err == nil {
			t.Errorf("accepted stdout %q stderr %q", tc.stdout, tc.stderr)
		}
	}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// TestJavapBatchMatchesSingle is the kill set for the batched loader.
//
//	batch-drops-class: Ping and Echo parsed together equal one-class javap.
//	missing-class-discards-batch: a missing name in that JVM does not drop them.
//	stale-class-file-hits-cache: rewriting Ping.class misses the disk entry.
func TestJavapBatchMatchesSingle(t *testing.T) {
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(filepath.Join(src, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(src, "demo", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Ping.java", `package demo;
public class Ping {
    public int n;
    protected int p;
    int hidden;
    private int no;
    public Ping() {}
    public int get() { return n; }
    protected void poke() {}
    void pack() {}
}
`)
	write("Echo.java", `package demo;
public class Echo {
    public static final String ID = "e";
    public static int zero() { return 0; }
}
`)
	write("Base.java", `package demo;
public class Base {
    public int fromBase;
}
`)
	write("Child.java", `package demo;
public class Child extends Base {
    public int fromChild;
}
`)
	write("Outer.java", `package demo;
public class Outer<H extends java.util.List<String>> {
    public H item;
    public class Inner {
        public H value;
        public void use(Outer<H>.Inner other) {}
    }
}
`)
	out := filepath.Join(dir, "classes")
	cmd := child.Command(javac, "-g:none", "-d", out, "-sourcepath", src,
		filepath.Join(src, "demo", "Ping.java"),
		filepath.Join(src, "demo", "Echo.java"),
		filepath.Join(src, "demo", "Outer.java"),
		filepath.Join(src, "demo", "Base.java"),
		filepath.Join(src, "demo", "Child.java"))
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, msg)
	}
	cp := []string{out}
	cache := t.TempDir()

	solo := newClassFiles(t, cp)
	solo.cacheRoot = filepath.Join(cache, "solo")
	onePing := solo.get("demo/Ping")
	oneEcho := solo.get("demo/Echo")
	oneOuter := solo.get("demo/Outer")
	oneInner := solo.get("demo/Outer$Inner")
	if solo.procs != 4 {
		t.Fatalf("one-class path started %d javap processes, want 4", solo.procs)
	}

	// batch-drops-class and missing-class-discards-batch.
	batch := newClassFiles(t, cp)
	batch.cacheRoot = filepath.Join(cache, "batch")
	batch.load([]string{"demo/Ping", "demo/DoesNotExist", "demo/Echo", "demo/Outer", "demo/Outer$Inner", "demo/AlsoMissing"})
	if batch.get("demo/DoesNotExist") != nil {
		t.Fatal("missing class was parsed as a real class")
	}
	sameInfo(t, onePing, batch.get("demo/Ping"))
	sameInfo(t, oneEcho, batch.get("demo/Echo"))
	sameInfo(t, oneOuter, batch.get("demo/Outer"))
	sameInfo(t, oneInner, batch.get("demo/Outer$Inner"))
	if batch.procs != 1 {
		t.Fatalf("batch started %d javap processes, want 1", batch.procs)
	}
	if !sameMap(solo.inner, batch.inner) {
		t.Fatalf("inner map\nsolo %v\nbatch %v", solo.inner, batch.inner)
	}

	// A subclass header names its superclass. The superclass must keep
	// its own members (batch-assigns-chunk-to-mentioned-supertype).
	hier := newClassFiles(t, cp)
	hier.cacheRoot = filepath.Join(cache, "hier")
	hier.load([]string{"demo/Base", "demo/Child"})
	base, sub := hier.get("demo/Base"), hier.get("demo/Child")
	if base == nil || sub == nil {
		t.Fatal("Base or Child missing from a batch that named both")
	}
	has := func(ci *classInfo, name string) bool {
		for _, m := range ci.members {
			if m.name == name {
				return true
			}
		}
		return false
	}
	if !has(base, "fromBase") || has(base, "fromChild") {
		t.Fatalf("Base members = %+v", base.members)
	}
	if !has(sub, "fromChild") || has(sub, "fromBase") {
		t.Fatalf("Child members = %+v", sub.members)
	}

	// A private member must not appear: the parser's keep-set.
	for _, m := range batch.get("demo/Ping").members {
		if m.name == "hidden" || m.name == "no" || m.name == "pack" {
			t.Fatalf("kept a non-public member %s", m.name)
		}
	}

	// Disk hit: the same bytes start no JVM.
	again := newClassFiles(t, cp)
	again.cacheRoot = batch.cacheRoot
	again.load([]string{"demo/Ping", "demo/Echo", "demo/Outer", "demo/Outer$Inner"})
	if again.procs != 0 {
		t.Fatalf("disk cache still ran javap %d times", again.procs)
	}
	if again.diskHits < 4 {
		t.Fatalf("disk hits %d, want 4", again.diskHits)
	}
	sameInfo(t, onePing, again.get("demo/Ping"))

	// A damaged cache entry must not silently drop public members.
	b, ok := batch.classBytes("demo/Ping")
	if !ok {
		t.Fatal("missing Ping.class")
	}
	path, ok := batch.cacheFile(fmt.Sprintf("%x", sha256.Sum256(b)))
	if !ok {
		t.Fatal("no cache file for Ping")
	}
	if err := os.WriteFile(path, []byte("public class demo.Ping {\n}"), 0o600); err != nil {
		t.Fatal(err)
	}
	repaired := newClassFiles(t, cp)
	repaired.cacheRoot = batch.cacheRoot
	sameInfo(t, onePing, repaired.get("demo/Ping"))
	if repaired.procs != 1 {
		t.Fatal("corrupt cache entry was not reloaded")
	}

	// A miss is not cached: the next process still asks javap.
	miss := newClassFiles(t, cp)
	miss.cacheRoot = batch.cacheRoot
	if miss.get("demo/DoesNotExist") != nil {
		t.Fatal("cached a negative lookup")
	}
	if miss.procs != 1 {
		t.Fatalf("negative lookup started %d processes, want 1", miss.procs)
	}

	// warm prefetches and get installs the same members. Nested claimed
	// types are roots, as modelprobe passes claimedTypes.
	warmed := newClassFiles(t, cp)
	warmed.cacheRoot = filepath.Join(cache, "warm")
	warmed.warm([]string{"demo/Ping", "demo/Echo", "demo/Outer", "demo/Outer$Inner"})
	// Measured 2026-12-16: the four fixtures share one JVM, then
	// String and List, then the interfaces those name (including
	// SequencedCollection), then Collection. One process per class
	// would be four fixtures plus each of those JDK types.
	if warmed.procs != 4 {
		t.Fatalf("warm started %d processes, want 4 (fixtures, the JDK types they name, and two super rounds)", warmed.procs)
	}
	procs := warmed.procs
	sameInfo(t, onePing, warmed.get("demo/Ping"))
	sameInfo(t, oneEcho, warmed.get("demo/Echo"))
	sameInfo(t, oneOuter, warmed.get("demo/Outer"))
	sameInfo(t, oneInner, warmed.get("demo/Outer$Inner"))
	if warmed.procs != procs {
		t.Fatalf("get after warm started another javap (%d -> %d)", procs, warmed.procs)
	}

	// stale-class-file-hits-cache.
	write("Ping.java", `package demo;
public class Ping {
    public int n;
    public int extra;
    protected int p;
    public Ping() {}
    public int get() { return n; }
    protected void poke() {}
}
`)
	re := child.Command(javac, "-d", out, "-sourcepath", src, filepath.Join(src, "demo", "Ping.java"))
	if msg, err := re.CombinedOutput(); err != nil {
		t.Fatalf("rejavac: %v\n%s", err, msg)
	}
	stale := newClassFiles(t, cp)
	stale.cacheRoot = batch.cacheRoot
	got := stale.get("demo/Ping")
	if got == nil {
		t.Fatal("recompiled Ping was nil")
	}
	if stale.procs != 1 {
		t.Fatalf("changed class file started %d processes, want 1 (stale cache hit)", stale.procs)
	}
	found := false
	for _, m := range got.members {
		if m.name == "extra" {
			found = true
		}
	}
	if !found {
		t.Fatal("changed class file returned the cached members")
	}
}

func sameInfo(t *testing.T, a, b *classInfo) {
	t.Helper()
	if a == nil || b == nil {
		t.Fatalf("class nil solo=%v other=%v", a == nil, b == nil)
	}
	if a.header != b.header || a.isAbstract != b.isAbstract || a.isIface != b.isIface {
		t.Fatalf("header\n%q\n%q", a.header, b.header)
	}
	if strings.Join(a.typeParams, ",") != strings.Join(b.typeParams, ",") || strings.Join(a.bounds, ",") != strings.Join(b.bounds, ",") {
		t.Fatalf("type params %v %v vs %v %v", a.typeParams, a.bounds, b.typeParams, b.bounds)
	}
	if strings.Join(a.supers, "|") != strings.Join(b.supers, "|") {
		t.Fatalf("supers %v vs %v", a.supers, b.supers)
	}
	if len(a.members) != len(b.members) {
		t.Fatalf("member count %d vs %d\n%v\n%v", len(a.members), len(b.members), a.members, b.members)
	}
	for i := range a.members {
		if a.members[i] != b.members[i] {
			t.Fatalf("member %d\n%+v\n%+v", i, a.members[i], b.members[i])
		}
	}
}

func sameMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
