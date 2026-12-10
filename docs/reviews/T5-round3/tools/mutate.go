//go:build ignore

// mutate builds the malformed class files and jars for the round-3 review.
//
//	GOWORK=off go run docs/reviews/T5-round3/tools/mutate.go <sub> [args]
//
// Subcommands: trunc, empty, rename, attr, opcode, dupjar, bootjar, bootdup.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	switch os.Args[1] {
	case "trunc":
		b, err := os.ReadFile(os.Args[2])
		must(err)
		if len(b) < 8 {
			panic("short")
		}
		must(os.WriteFile(os.Args[3], b[:len(b)/2], 0o644))
	case "empty":
		must(os.WriteFile(os.Args[2], nil, 0o644))
	case "rename":
		// rename <in> <out> <old> <new>, same length
		old, neu := os.Args[4], os.Args[5]
		if len(old) != len(neu) {
			panic("length")
		}
		b, err := os.ReadFile(os.Args[2])
		must(err)
		n := replaceUTF8(b, old, neu)
		if n != 1 {
			panic(fmt.Sprintf("replaced %d", n))
		}
		must(os.WriteFile(os.Args[3], b, 0o644))
	case "attr":
		b, err := os.ReadFile(os.Args[2])
		must(err)
		out := addUnknownAttribute(b)
		must(os.WriteFile(os.Args[3], out, 0o644))
	case "opcode":
		b, err := os.ReadFile(os.Args[2])
		must(err)
		out, pos := patchFirstOpcode(b, 0xcb)
		fmt.Fprintf(os.Stderr, "patched byte at %d\n", pos)
		must(os.WriteFile(os.Args[3], out, 0o644))
	case "dupjar":
		// two app entries, same class bytes, different paths
		b, err := os.ReadFile(os.Args[2])
		must(err)
		writeZip(os.Args[3], map[string][]byte{
			"r3/Dup.class":   b,
			"other/Dup.class": b,
		})
	case "bootjar":
		// BOOT-INF/classes copy and a library copy with a different body
		app, err := os.ReadFile(os.Args[2])
		must(err)
		lib, err := os.ReadFile(os.Args[3])
		must(err)
		libJar := zipBytes(map[string][]byte{"r3/Shadow.class": lib})
		writeZip(os.Args[4], map[string][]byte{
			"META-INF/MANIFEST.MF":      []byte("Manifest-Version: 1.0\nMain-Class: org.springframework.boot.loader.launch.JarLauncher\n"),
			"BOOT-INF/classes/r3/Shadow.class": app,
			"BOOT-INF/lib/lib.jar":      libJar,
		})
	case "bootdup":
		// same internal name twice under BOOT-INF/classes
		a, err := os.ReadFile(os.Args[2])
		must(err)
		b, err := os.ReadFile(os.Args[3])
		must(err)
		writeZip(os.Args[4], map[string][]byte{
			"META-INF/MANIFEST.MF": []byte("Manifest-Version: 1.0\n"),
			"BOOT-INF/classes/r3/Shadow.class": a,
			"BOOT-INF/classes/other/Shadow.class": b,
		})
	default:
		panic(os.Args[1])
	}
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func replaceUTF8(b []byte, old, neu string) int {
	p := parser{b: b}
	if p.u4() != 0xCAFEBABE {
		panic("magic")
	}
	p.u2()
	p.u2()
	n := 0
	count := int(p.u2())
	for i := 1; i < count; i++ {
		tag := p.u1()
		switch tag {
		case 1:
			ln := int(p.u2())
			s := string(p.b[p.i : p.i+ln])
			if s == old {
				copy(p.b[p.i:p.i+ln], neu)
				n++
			}
			p.i += ln
		case 7, 8, 16, 19, 20:
			p.u2()
		case 15:
			p.u1()
			p.u2()
		case 3, 4, 9, 10, 11, 12, 17, 18:
			p.u2()
			p.u2()
		case 5, 6:
			p.u4()
			p.u4()
			i++
		default:
			panic(fmt.Sprintf("tag %d at %d", tag, p.i))
		}
	}
	return n
}

func addUnknownAttribute(b []byte) []byte {
	p := parser{b: b}
	skipToClassAttributes(&p)
	// p.i is at attributes_count. Pick a Utf8 index that is not a known
	// class attribute name: the first Utf8 whose text is not in the set.
	nameIdx := firstUninterestingUTF8(b)
	attrCountOff := p.i
	count := int(p.u2())
	for i := 0; i < count; i++ {
		p.u2()
		p.skip(int(p.u4()))
	}
	if p.i != len(b) {
		panic(fmt.Sprintf("trailing %d", len(b)-p.i))
	}
	out := append([]byte{}, b...)
	binary.BigEndian.PutUint16(out[attrCountOff:], uint16(count+1))
	var extra [8]byte
	binary.BigEndian.PutUint16(extra[0:], nameIdx)
	binary.BigEndian.PutUint32(extra[2:], 2)
	out = append(out, extra[:]...)
	out = append(out, 0xab, 0xcd)
	return out
}

func firstUninterestingUTF8(b []byte) uint16 {
	known := map[string]bool{
		"Signature": true, "SourceFile": true,
		"RuntimeVisibleAnnotations": true, "RuntimeInvisibleAnnotations": true,
		"InnerClasses": true, "NestHost": true, "Record": true, "BootstrapMethods": true,
		"Code": true, "Exceptions": true, "ConstantValue": true,
	}
	p := parser{b: b}
	p.u4()
	p.u2()
	p.u2()
	count := int(p.u2())
	for i := 1; i < count; i++ {
		tag := p.u1()
		switch tag {
		case 1:
			ln := int(p.u2())
			s := string(p.b[p.i : p.i+ln])
			idx := uint16(i)
			p.i += ln
			if !known[s] && s != "" {
				return idx
			}
		case 7, 8, 16, 19, 20:
			p.u2()
		case 15:
			p.u1()
			p.u2()
		case 3, 4, 9, 10, 11, 12, 17, 18:
			p.u2()
			p.u2()
		case 5, 6:
			p.u4()
			p.u4()
			i++
		default:
			panic(tag)
		}
	}
	panic("no utf8")
}

func patchFirstOpcode(b []byte, op byte) ([]byte, int) {
	p := parser{b: append([]byte{}, b...)}
	skipToMethods(&p)
	n := int(p.u2())
	if n == 0 {
		panic("no methods")
	}
	// first method
	p.u2()
	p.u2()
	p.u2()
	ac := int(p.u2())
	for i := 0; i < ac; i++ {
		nameOff := p.i
		nameIdx := p.u2()
		ln := int(p.u4())
		start := p.i
		if utf8At(b, nameIdx) == "Code" {
			// max_stack, max_locals, code_length, code
			p.u2()
			p.u2()
			cl := int(p.u4())
			if cl < 1 {
				panic("empty code")
			}
			pos := p.i
			p.b[pos] = op
			return p.b, pos
		}
		_ = nameOff
		p.i = start + ln
	}
	panic("no code")
}

func utf8At(b []byte, idx uint16) string {
	p := parser{b: b}
	p.u4()
	p.u2()
	p.u2()
	count := int(p.u2())
	for i := 1; i < count; i++ {
		tag := p.u1()
		switch tag {
		case 1:
			ln := int(p.u2())
			s := string(p.b[p.i : p.i+ln])
			if uint16(i) == idx {
				return s
			}
			p.i += ln
		case 7, 8, 16, 19, 20:
			p.u2()
		case 15:
			p.u1()
			p.u2()
		case 3, 4, 9, 10, 11, 12, 17, 18:
			p.u2()
			p.u2()
		case 5, 6:
			p.u4()
			p.u4()
			i++
		default:
			panic(tag)
		}
	}
	return ""
}

func skipToClassAttributes(p *parser) {
	skipToMethods(p)
	skipMembers(p)
}

func skipToMethods(p *parser) {
	if p.u4() != 0xCAFEBABE {
		panic("magic")
	}
	p.u2()
	p.u2()
	skipCP(p)
	p.u2() // access
	p.u2()
	p.u2()
	in := int(p.u2())
	p.skip(in * 2)
	skipMembers(p) // fields
}

func skipMembers(p *parser) {
	n := int(p.u2())
	for i := 0; i < n; i++ {
		p.u2()
		p.u2()
		p.u2()
		ac := int(p.u2())
		for j := 0; j < ac; j++ {
			p.u2()
			p.skip(int(p.u4()))
		}
	}
}

func skipCP(p *parser) {
	count := int(p.u2())
	for i := 1; i < count; i++ {
		tag := p.u1()
		switch tag {
		case 1:
			p.skip(int(p.u2()))
		case 7, 8, 16, 19, 20:
			p.u2()
		case 15:
			p.u1()
			p.u2()
		case 3, 4, 9, 10, 11, 12, 17, 18:
			p.u2()
			p.u2()
		case 5, 6:
			p.u4()
			p.u4()
			i++
		default:
			panic(fmt.Sprintf("tag %d", tag))
		}
	}
}

type parser struct {
	b []byte
	i int
}

func (p *parser) u1() byte {
	v := p.b[p.i]
	p.i++
	return v
}
func (p *parser) u2() uint16 {
	v := binary.BigEndian.Uint16(p.b[p.i:])
	p.i += 2
	return v
}
func (p *parser) u4() uint32 {
	v := binary.BigEndian.Uint32(p.b[p.i:])
	p.i += 4
	return v
}
func (p *parser) skip(n int) { p.i += n }

func writeZip(path string, files map[string][]byte) {
	must(os.WriteFile(path, zipBytes(files), 0o644))
}

func zipBytes(files map[string][]byte) []byte {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := w.Create(name)
		must(err)
		_, err = f.Write(data)
		must(err)
	}
	must(w.Close())
	return buf.Bytes()
}
