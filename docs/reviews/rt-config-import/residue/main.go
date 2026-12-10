//go:build jagoreview

// Command residue probes the README's documented spring.config.import residue:
// a directory-backed classpath where classpath:/a.properties and file:cp/a.properties
// refer to the same underlying file on disk.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/marcelocantos/jago/rt/config"
)

type answer struct {
	Found bool   `json:"found"`
	Value string `json:"value"`
}

type bootOut struct {
	Error   string            `json:"error"`
	Sources []string          `json:"property_sources"`
	Queries map[string]answer `json:"queries"`
}

func main() {
	lib420 := flag.String("lib420", "", "Boot 4.2.0 lib dir")
	lib413 := flag.String("lib413", "", "Boot 4.1.3 lib dir")
	javaBin := flag.String("java", "java", "java binary")
	work := flag.String("work", "", "scratch work dir")
	flag.Parse()

	absWork, _ := filepath.Abs(*work)
	recorderJava, _ := filepath.Abs("rt/config/testdata/recorder/Recorder.java")

	dir := filepath.Join(absWork, "residue-dir-cp")
	os.RemoveAll(dir)
	w := filepath.Join(dir, "work")
	cp := filepath.Join(w, "cp")
	os.MkdirAll(cp, 0o755)

	// application.properties imports classpath:/a.properties then b.properties
	// (b.properties beats a.properties). b.properties then imports file:cp/a.properties
	// (same underlying file on disk as classpath:/a.properties).
	os.WriteFile(filepath.Join(cp, "a.properties"), []byte("k=from-a\n"), 0o644)
	os.WriteFile(filepath.Join(w, "b.properties"), []byte("spring.config.import=file:cp/a.properties\nk=from-b\n"), 0o644)
	os.WriteFile(filepath.Join(w, "application.properties"), []byte("spring.config.import=classpath:/a.properties,b.properties\nk=base\n"), 0o644)

	env, gerr := config.Load(&config.Args{
		Dir:       w,
		Classpath: os.DirFS(cp),
	})
	if gerr != nil {
		fmt.Printf("Go Load error: %v\n", gerr)
	} else {
		gv, gok, _ := env.Lookup("k")
		fmt.Printf("Go:   k=(%v,%q) sources=%q\n", gok, gv, env.Sources())
	}

	for _, ln := range []struct{ name, lib string }{
		{"4.2.0", *lib420},
		{"4.1.3", *lib413},
	} {
		inFile := filepath.Join(dir, "in-"+ln.name+".txt")
		outFile := filepath.Join(dir, "out-"+ln.name+".json")
		os.WriteFile(inFile, []byte("query\tk\n"), 0o644)
		cmd := exec.Command(*javaBin, "-XX:TieredStopAtLevel=1", "-XX:+UseSerialGC",
			"-cp", cp+string(os.PathListSeparator)+filepath.Join(ln.lib, "*"),
			recorderJava, inFile, outFile)
		cmd.Dir = w
		cmd.Env = []string{}
		var buf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &buf, &buf
		if err := cmd.Run(); err != nil {
			fmt.Printf("Boot %s error: %v\n%s\n", ln.name, err, buf.String())
			continue
		}
		data, _ := os.ReadFile(outFile)
		var out bootOut
		json.Unmarshal(data, &out)
		q := out.Queries["k"]
		fmt.Printf("Boot %s: k=(%v,%q) err=%q sources=%q\n", ln.name, q.Found, q.Value, out.Error, out.Sources)
	}
}
