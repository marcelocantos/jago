// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/internal/jdk"
)

// javapParseGen is part of the disk-cache key. Bump it when parseClass
// changes, so a new parser cannot read a chunk the old one wrote.
const javapParseGen = "modelprobe-javap-2"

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
	args := []string{"-p", "-s", "-cp", strings.Join(c.cp, string(os.PathListSeparator))}
	for _, n := range names {
		args = append(args, strings.ReplaceAll(n, "/", "."))
	}
	cmd := exec.Command(javap, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	start := time.Now()
	stdout, err := cmd.Output()
	c.javapSec += time.Since(start).Seconds()
	c.procs++
	// A missing name does not fail the process when another class was
	// found (JDK 21 exits 0 and writes "class not found" to stderr).
	// An empty stdout is a miss for every name in this batch. A crash
	// with no class text is logged; class-not-found is the ordinary miss.
	if err != nil && len(bytes.TrimSpace(stdout)) == 0 {
		msg := stderr.String()
		if !strings.Contains(msg, "class not found") {
			c.t.Logf("javap: %v: %s", err, firstLine(msg))
		}
	}
	assigned := assignChunks(names, string(stdout))
	for _, n := range names {
		c.pending[n] = assigned[n]
		c.have[n] = true
	}
}

// install parses a fetched class and applies its inner-name mentions
// in source order. Parsing a class the header does not name still
// applies those mentions, then caches nil, matching the old one-class
// path. A nil class is not written to the disk cache.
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
// the walk. JDK classes stay lazy: they are not in the application
// jars and the walk stops at java.lang.Object for the member list.
// Sixteen waves is a prefetch bound, not a result bound; anything left
// is fetched when get asks.
func (c *classFiles) warm(roots []string) {
	wave := dedupeNames(roots)
	visited := map[string]bool{}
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
					if prefetchable(cand) && !visited[cand] {
						next = append(next, cand)
					}
				}
			}
			for _, m := range ci.members {
				for _, t := range descriptorTypes(m.descriptor) {
					if prefetchable(t) && !visited[t] {
						next = append(next, t)
					}
				}
			}
		}
		if !progress {
			break
		}
		wave = dedupeNames(next)
	}
}

func prefetchable(internal string) bool {
	switch {
	case strings.HasPrefix(internal, "java/"),
		strings.HasPrefix(internal, "javax/"),
		strings.HasPrefix(internal, "jdk/"),
		strings.HasPrefix(internal, "sun/"):
		return false
	}
	return internal != ""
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
	if !strings.Contains(ci.header, strings.ReplaceAll(internal, "/", ".")) {
		return nil, inners
	}
	return ci, inners
}

func splitJavapChunks(out string) []string {
	const marker = "Compiled from "
	var chunks []string
	rest := out
	for {
		i := strings.Index(rest, marker)
		if i < 0 {
			break
		}
		rest = rest[i:]
		j := strings.Index(rest[len(marker):], "\n"+marker)
		if j < 0 {
			chunks = append(chunks, rest)
			break
		}
		end := len(marker) + j
		chunks = append(chunks, rest[:end])
		rest = rest[end+1:]
	}
	return chunks
}

func chunkHeader(chunk string) string {
	for _, line := range strings.Split(chunk, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Compiled from") || line == "}" {
			continue
		}
		return strings.TrimSuffix(line, " {")
	}
	return ""
}

func isClassChar(b byte) bool {
	return b == '$' || b == '.' || b == '_' ||
		(b >= '0' && b <= '9') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= 'a' && b <= 'z')
}

// declaredClass is the class, interface, enum or annotation a javap
// header declares. Names in extends or implements are not it: a batch
// that keyed on "header contains this name" gave a subclass's members
// to its superclass (Foo inside "class Foo extends Bar").
func declaredClass(header string) string {
	for _, kw := range []string{"@interface", "interface", "enum", "class"} {
		rest := header
		for {
			j := strings.Index(rest, kw)
			if j < 0 {
				break
			}
			beforeOK := j == 0 || !isClassChar(rest[j-1])
			end := j + len(kw)
			afterOK := end >= len(rest) || !isClassChar(rest[end])
			rest = rest[end:]
			if !beforeOK || !afterOK {
				continue
			}
			name := strings.TrimSpace(rest)
			n := 0
			for n < len(name) && isClassChar(name[n]) {
				n++
			}
			if n > 0 {
				return name[:n]
			}
		}
	}
	return ""
}

// assignChunks maps each requested internal name to the javap chunk
// that declares that class. One requested name and one chunk that
// declares something else still gets that chunk, so a single-class
// javap that prints a different spelling is parsed and then nilled
// exactly as before.
func assignChunks(requested []string, stdout string) map[string]string {
	out := map[string]string{}
	for _, n := range requested {
		out[n] = ""
	}
	chunks := splitJavapChunks(stdout)
	for _, chunk := range chunks {
		declared := declaredClass(chunkHeader(chunk))
		if declared == "" {
			continue
		}
		for _, n := range requested {
			if out[n] != "" {
				continue
			}
			if declared == strings.ReplaceAll(n, "/", ".") {
				out[n] = chunk
			}
		}
	}
	if len(requested) == 1 && out[requested[0]] == "" && len(chunks) == 1 {
		out[requested[0]] = chunks[0]
	}
	return out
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
		c.jarReaders = append(c.jarReaders, r)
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
	ci, _ := parseClass(internal, string(data))
	if ci == nil {
		return "", false
	}
	return string(data), true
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
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(chunk), 0o644); err != nil {
		c.t.Logf("javap cache: %v", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		c.t.Logf("javap cache: %v", err)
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
	cmd := exec.Command(javac, "-d", out, "-sourcepath", src,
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
	batch.load([]string{"demo/Ping", "demo/DoesNotExist", "demo/Echo", "demo/Outer", "demo/Outer$Inner"})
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
	base, child := hier.get("demo/Base"), hier.get("demo/Child")
	if base == nil || child == nil {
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
	if !has(child, "fromChild") || has(child, "fromBase") {
		t.Fatalf("Child members = %+v", child.members)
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
	if warmed.procs != 1 {
		t.Fatalf("warm started %d processes, want 1", warmed.procs)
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
	re := exec.Command(javac, "-d", out, "-sourcepath", src, filepath.Join(src, "demo", "Ping.java"))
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
