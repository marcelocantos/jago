// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package view renders Thymeleaf templates (standard dialect, HTML
// mode, with Spring's message source) as the Thymeleaf an application
// was recorded with renders them, byte for byte.
//
// It implements a closed subset and refuses the rest: Compile reads
// every template, and a template that uses anything outside the
// subset is refused by name with the construct and line, together
// with every view that can reach it. Nothing is rendered by guessing.
// README.md lists the subset and the evidence.
package view

import (
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"
)

// Options are the application's view settings.
type Options struct {
	// Prefix and Suffix are spring.thymeleaf.prefix and suffix without
	// "classpath:": "templates/" and ".html" when empty.
	Prefix, Suffix string
	// MessagesBasename is spring.messages.basename ("messages" when
	// empty).
	MessagesBasename string
	// FallbackLocale is the JVM's default locale when
	// spring.messages.fallback-to-system-locale is true (Boot's
	// default), "" when it is false.
	FallbackLocale string
}

// RequestContext is what a rendering takes from its request.
type RequestContext struct {
	// Locale is the resolved locale, as Locale.toString gives it
	// ("de", "en_US").
	Locale string
	// ContextPath is the servlet context path, "" for the root.
	ContextPath string
	// EncodeURL is HttpServletResponse.encodeURL as the application's
	// filters wrap it (session id rewriting, resource URL versions).
	// Nil leaves URLs as they are.
	EncodeURL func(string) string
}

// Engine holds an application's compiled templates and messages.
type Engine struct {
	opts      Options
	templates map[string]*template
	messages  *messages
}

type template struct {
	name  string
	nodes []*node
	errs  []error  // why this template is refused
	refs  []string // templates its fragment expressions name
}

// Fragment is the value of a fragment expression.
type Fragment struct {
	nodes []*node
	args  []any
}

// Compile reads every template under the prefix and the message
// bundles. An unreadable resource is an error; an unsupported
// construct is not: it refuses the template (see Refusals and Check).
func Compile(classpath fs.FS, opts Options) (*Engine, error) {
	if opts.Prefix == "" {
		opts.Prefix = "templates/"
	}
	if opts.Suffix == "" {
		opts.Suffix = ".html"
	}
	if opts.MessagesBasename == "" {
		opts.MessagesBasename = "messages"
	}
	e := &Engine{opts: opts, templates: map[string]*template{}}
	root := strings.TrimSuffix(opts.Prefix, "/")
	err := fs.WalkDir(classpath, root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, opts.Suffix) {
			return nil
		}
		data, err := fs.ReadFile(classpath, path)
		if err != nil {
			return err
		}
		t := &template{name: strings.TrimSuffix(strings.TrimPrefix(path, opts.Prefix), opts.Suffix)}
		e.templates[t.name] = t
		nodes, err := parseTemplate(t, string(data))
		if err != nil {
			t.errs = append(t.errs, err)
			return nil
		}
		t.nodes = nodes
		t.compile(nodes)
		return nil
	})
	if err != nil {
		return nil, err
	}
	e.messages, err = loadMessages(classpath, opts.MessagesBasename, opts.FallbackLocale)
	if err != nil {
		return nil, err
	}
	return e, nil
}

// Templates lists every template found, sorted.
func (e *Engine) Templates() []string {
	var out []string
	for name := range e.templates {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Check reports why a view cannot be rendered: the refusals of its
// template and of every template its fragment expressions can reach.
// Nil means the view is inside the supported subset.
func (e *Engine) Check(view string) []error {
	seen := map[string]bool{}
	var errs []error
	var visit func(name, from string)
	visit = func(name, from string) {
		if seen[name] {
			return
		}
		seen[name] = true
		t := e.templates[name]
		if t == nil {
			if from == "" {
				errs = append(errs, fmt.Errorf("template %q not found", name))
			} else {
				errs = append(errs, fmt.Errorf("template %q, named by %q, not found", name, from))
			}
			return
		}
		errs = append(errs, t.errs...)
		for _, ref := range t.refs {
			visit(ref, name)
		}
	}
	visit(view, "")
	return errs
}

// Render writes the view. A view outside the supported subset is an
// error and nothing is written.
func (e *Engine) Render(w io.Writer, view string, model map[string]any, rc RequestContext) error {
	if errs := e.Check(view); len(errs) > 0 {
		return fmt.Errorf("view %q is not supported: %w", view, errs[0])
	}
	r := &render{eng: e, rc: rc}
	sc := &scope{r: r, vars: model}
	if err := r.nodes(e.templates[view].nodes, sc); err != nil {
		return fmt.Errorf("view %q: %w", view, err)
	}
	_, err := io.WriteString(w, r.out.String())
	return err
}

// selectFragment finds the elements a selector names: a th:fragment of
// that name or an element of that name, outermost matches only.
func (t *template) selectFragment(sel string) []*node {
	var out []*node
	var walk func(nodes []*node)
	walk = func(nodes []*node) {
		for _, n := range nodes {
			if n.kind != nElem {
				continue
			}
			if n.name == sel || n.proc != nil && n.proc.fragment != nil && n.proc.fragment.name == sel {
				out = append(out, n)
				continue
			}
			walk(n.children)
		}
	}
	walk(t.nodes)
	return out
}
