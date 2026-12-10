// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import "sync"

// InputStream, Properties and the class loader's resources.

var (
	inputStreamClass = jdkClass("java.io.ByteArrayInputStream", KindClass)
	propertiesClass  = jdkClass("java.util.Properties", KindClass)
	classLoaderClass = jdkClass("jdk.internal.loader.ClassLoaders$AppClassLoader", KindClass)
)

// InputStream is java.io.InputStream.
type InputStream interface {
	Read() int32
	ReadAllBytes() []int8
	Available() int32
	Close()
	Class_() *Class
}

// ByteArrayInputStream is java.io.ByteArrayInputStream.
type ByteArrayInputStream struct {
	Object
	data []byte
	pos  int
}

// NewByteArrayInputStream is `new ByteArrayInputStream(byte[])`.
func NewByteArrayInputStream(b []int8) *ByteArrayInputStream {
	if b == nil {
		panic(NewNullPointerException("Cannot read the array length because \"buf\" is null"))
	}
	data := make([]byte, len(b))
	for i, v := range b {
		data[i] = byte(v)
	}
	s := &ByteArrayInputStream{data: data}
	s.SetSelf(s)
	return s
}

func (s *ByteArrayInputStream) Class_() *Class { return inputStreamClass }

// Read is InputStream.read(): the next byte, or -1.
func (s *ByteArrayInputStream) Read() int32 {
	if s.pos >= len(s.data) {
		return -1
	}
	b := s.data[s.pos]
	s.pos++
	return int32(b)
}

// ReadAllBytes is InputStream.readAllBytes.
func (s *ByteArrayInputStream) ReadAllBytes() []int8 {
	out := make([]int8, len(s.data)-s.pos)
	for i := range out {
		out[i] = int8(s.data[s.pos+i])
	}
	s.pos = len(s.data)
	return out
}

func (s *ByteArrayInputStream) Available() int32 { return int32(len(s.data) - s.pos) }

// Close is ByteArrayInputStream.close: it has no effect.
func (s *ByteArrayInputStream) Close() {}

// ClassLoader is java.lang.ClassLoader, the application's.
type ClassLoader struct{ Object }

var (
	appLoader = func() *ClassLoader { l := &ClassLoader{}; l.SetSelf(l); return l }()
	resources = struct {
		sync.Mutex
		byName map[string][]byte
	}{byName: map[string][]byte{}}
)

func (l *ClassLoader) Class_() *Class { return classLoaderClass }

// RegisterResource makes a classpath resource (a file under
// src/main/resources of the Java application) readable through
// ClassLoader.getResourceAsStream. Generated code registers the ones the
// application ships.
func RegisterResource(name string, data []byte) {
	resources.Lock()
	resources.byName[name] = data
	resources.Unlock()
}

// GetClassLoader is Class.getClassLoader: the application loader for an
// application class, null (the bootstrap loader) for a JDK class.
func (c *Class) GetClassLoader() *ClassLoader {
	if c.jdk {
		return nil
	}
	return appLoader
}

// GetResourceAsStream is ClassLoader.getResourceAsStream: a new stream
// over the resource, null when there is none.
func (l *ClassLoader) GetResourceAsStream(name string) InputStream {
	if name == NullString {
		panic(NewNullPointerException(NullString))
	}
	resources.Lock()
	data, ok := resources.byName[name]
	resources.Unlock()
	if !ok {
		return nil
	}
	s := &ByteArrayInputStream{data: data}
	s.SetSelf(s)
	return s
}

// Properties is java.util.Properties: string keys and values (a key or
// value that is not a string is never stored by the methods modelled).
type Properties struct {
	Object
	m        map[string]string
	defaults *Properties
}

// NewProperties is `new Properties()`.
func NewProperties() *Properties {
	p := &Properties{m: map[string]string{}}
	p.SetSelf(p)
	return p
}

func (p *Properties) Class_() *Class { return propertiesClass }

// SetProperty is Properties.setProperty.
func (p *Properties) SetProperty(k, v string) any {
	if k == NullString || v == NullString {
		panic(NewNullPointerException(NullString))
	}
	old, had := p.m[k]
	p.m[k] = v
	if !had {
		return nil
	}
	return old
}

// GetProperty is Properties.getProperty(String).
func (p *Properties) GetProperty(k string) string {
	if k == NullString {
		panic(NewNullPointerException("Cannot invoke \"Object.hashCode()\" because \"key\" is null"))
	}
	if v, ok := p.m[k]; ok {
		return v
	}
	if p.defaults != nil {
		return p.defaults.GetProperty(k)
	}
	return NullString
}

// GetPropertyDefault is Properties.getProperty(String, String).
func (p *Properties) GetPropertyDefault(k, def string) string {
	if v := p.GetProperty(k); v != NullString {
		return v
	}
	return def
}

// Size is Properties.size.
func (p *Properties) Size() int32 { return int32(len(p.m)) }

// Load is Properties.load(InputStream): the line reader and escape
// processing of the JDK, over the stream's bytes read as ISO-8859-1.
func (p *Properties) Load(in InputStream) {
	if in == nil {
		panic(NewNullPointerException(NullString))
	}
	raw := in.ReadAllBytes()
	buf := make([]uint16, len(raw))
	for i, b := range raw {
		buf[i] = uint16(uint8(b))
	}
	lr := &propLineReader{in: buf}
	for {
		line, ok := lr.readLine()
		if !ok {
			return
		}
		limit := len(line)
		keyLen, valueStart := 0, limit
		hasSep, precedingBackslash := false, false
		for keyLen < limit {
			c := line[keyLen]
			if (c == '=' || c == ':') && !precedingBackslash {
				valueStart = keyLen + 1
				hasSep = true
				break
			} else if (c == ' ' || c == '\t' || c == '\f') && !precedingBackslash {
				valueStart = keyLen + 1
				break
			}
			if c == '\\' {
				precedingBackslash = !precedingBackslash
			} else {
				precedingBackslash = false
			}
			keyLen++
		}
		for valueStart < limit {
			c := line[valueStart]
			if c != ' ' && c != '\t' && c != '\f' {
				if !hasSep && (c == '=' || c == ':') {
					hasSep = true
				} else {
					break
				}
			}
			valueStart++
		}
		key := propLoadConvert(line[:keyLen])
		value := propLoadConvert(line[valueStart:limit])
		p.m[key] = value
	}
}

// propLineReader is Properties.LineReader over a whole input.
type propLineReader struct {
	in  []uint16
	off int
}

func (r *propLineReader) readLine() ([]uint16, bool) {
	var line []uint16
	skipWhiteSpace, appendedLineBegin, precedingBackslash := true, false, false
	for {
		if r.off >= len(r.in) {
			if len(line) == 0 {
				return nil, false
			}
			if precedingBackslash {
				return line[:len(line)-1], true
			}
			return line, true
		}
		c := r.in[r.off]
		r.off++
		if skipWhiteSpace {
			if c == ' ' || c == '\t' || c == '\f' {
				continue
			}
			if !appendedLineBegin && (c == '\r' || c == '\n') {
				continue
			}
			skipWhiteSpace = false
			appendedLineBegin = false
		}
		if len(line) == 0 && (c == '#' || c == '!') {
			// A comment runs to the end of the line.
			for {
				if r.off >= len(r.in) {
					return nil, false
				}
				b := r.in[r.off]
				r.off++
				if b == '\r' || b == '\n' {
					break
				}
			}
			skipWhiteSpace = true
			continue
		}
		if c != '\n' && c != '\r' {
			line = append(line, c)
			if c == '\\' {
				precedingBackslash = !precedingBackslash
			} else {
				precedingBackslash = false
			}
			continue
		}
		if len(line) == 0 {
			skipWhiteSpace = true
			continue
		}
		if r.off >= len(r.in) {
			if precedingBackslash {
				return line[:len(line)-1], true
			}
			return line, true
		}
		if precedingBackslash {
			line = line[:len(line)-1]
			skipWhiteSpace, appendedLineBegin, precedingBackslash = true, true, false
			if c == '\r' && r.in[r.off] == '\n' {
				r.off++
			}
			continue
		}
		return line, true
	}
}

func propLoadConvert(in []uint16) string {
	hasBackslash := false
	for _, c := range in {
		if c == '\\' {
			hasBackslash = true
			break
		}
	}
	if !hasBackslash {
		return fromUnits(in)
	}
	var out []uint16
	for off := 0; off < len(in); {
		c := in[off]
		off++
		if c != '\\' {
			out = append(out, c)
			continue
		}
		c = in[off]
		off++
		if c == 'u' {
			if off > len(in)-4 {
				panic(NewIllegalArgumentException("Malformed \\uxxxx encoding."))
			}
			v := 0
			for i := 0; i < 4; i++ {
				d := in[off]
				off++
				switch {
				case d >= '0' && d <= '9':
					v = v<<4 + int(d-'0')
				case d >= 'a' && d <= 'f':
					v = v<<4 + 10 + int(d-'a')
				case d >= 'A' && d <= 'F':
					v = v<<4 + 10 + int(d-'A')
				default:
					panic(NewIllegalArgumentException("Malformed \\uxxxx encoding."))
				}
			}
			out = append(out, uint16(v))
			continue
		}
		switch c {
		case 't':
			c = '\t'
		case 'r':
			c = '\r'
		case 'n':
			c = '\n'
		case 'f':
			c = '\f'
		}
		out = append(out, c)
	}
	return fromUnits(out)
}
