// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/web"
)

// pageView serves a view over one page of a repository's findAll
// (PageView). The repository's @Cacheable keeps each page under its
// PageRequest, which differs only in the page index here.
type pageView struct {
	*repository
	pages *pageCache
}

// pageCache is one Caffeine cache's PageRequest entries: unbounded, and,
// like a manual cache read and written around the call, not atomic.
type pageCache struct {
	mu    sync.Mutex
	pages map[int32]object
}

func (c *pageCache) get(index int32) object {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pages[index]
}

func (c *pageCache) put(index int32, page object) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pages[index] = page
}

func (p *pageView) serve(w http.ResponseWriter, c *web.Ctx) {
	r := p.repository
	if r.Effects.Locale != "" && !changeLocale(c, r.Effects.Locale) {
		_, response := c.Servlet()
		response.SendError(http.StatusInternalServerError, "")
		return
	}
	c.ErrorHTML = func(status int) (string, string, bool) {
		view := r.ErrorViews[strconv.Itoa(status)]
		if view == nil {
			return "", "", false
		}
		body, language := view.content(c, nil)
		return body, language, true
	}
	pv := r.PageView
	p0 := r.Params[0]
	param := web.Param{Name: p0.Name, Type: p0.Type, Required: p0.Required, Default: p0.DefaultValue}
	// A primitive int binds by value; its default means it is never absent.
	number := web.RequestParam(c, &param, web.Int).(int32)
	req := c.Request
	th := java.NewThread(req.Context(), req.Method+" "+req.URL.Path)
	request := pageRequest{max(number, 1) - 1, pv.Size}
	page := p.pages.get(request.number)
	if page == nil && !failing(c, func() {
		if !request.valid() {
			// Spring Data refuses an offset beyond an int.
			panic("page offset exceeds Integer.MAX_VALUE")
		}
		page = r.execute(th, nil, request).(object)
		p.pages.put(request.number, page)
	}) {
		return
	}
	total := int32(page["totalPages"].(int64))
	if number < 1 || number > max(total, 1) {
		_, response := c.Servlet()
		tag, _, suffix := r.View.locale(c)
		response.SetHeader("Content-Language", tag)
		response.SendRedirect(sessionURL(pv.Redirect, suffix))
		return
	}
	model := object{pv.Current: number, pv.Total: total, pv.Items: page["totalElements"].(int64), pv.List: page["content"]}
	var body, tag string
	if !failing(c, func() { body, tag = r.View.content(c, model) }) {
		return
	}
	w.Header().Set("Content-Type", "text/html;charset=UTF-8")
	w.Header().Set("Content-Language", tag)
	if _, err := w.Write([]byte(body)); err != nil {
		log.Print(err)
	}
}

// failing runs f and answers an exception with Boot's 500 error page.
func failing(c *web.Ctx, f func()) (ok bool) {
	defer func() {
		if problem := recover(); problem != nil {
			log.Printf("%s: %v", c.Request.URL.Path, problem)
			_, response := c.Servlet()
			response.SendError(http.StatusInternalServerError, "")
			ok = false
		}
	}()
	f()
	return true
}

// verifyPage renders every sample of a page view in canonical form and
// requires the output the witness recorded from the app's own engine. No
// sample fails to render in the app, so a failure here is a difference.
func (r Read) verifyPage() (err error) {
	pv := r.PageView
	at := -1
	defer func() {
		if problem := recover(); problem != nil {
			err = fmt.Errorf("jpa: view %s differs from witnessed sample %d: %v", pv.View, at, problem)
		}
	}()
	for i, sample := range r.View.Samples {
		at = i
		model := object{
			pv.Current: int32(sample.Model[pv.Current].(float64)),
			pv.Total:   int32(sample.Model[pv.Total].(float64)),
			pv.Items:   int64(sample.Model[pv.Items].(float64)),
		}
		list := []object{}
		for _, raw := range sample.Model[pv.List].([]any) {
			list = append(list, sampleRow(raw.(map[string]any), r.Root, r.Relation))
		}
		model[pv.List] = list
		var b strings.Builder
		r.View.write(&b, r.View.Parts, model, &writer{canonical: true})
		if got := b.String(); got != sample.Output {
			at := 0
			for at < len(got) && at < len(sample.Output) && got[at] == sample.Output[at] {
				at++
			}
			return fmt.Errorf("jpa: view %s differs from witnessed sample %d at byte %d: %q, want %q",
				pv.View, i, at, got[at:min(len(got), at+60)], sample.Output[at:min(len(sample.Output), at+60)])
		}
	}
	if len(r.View.Samples) == 0 {
		return fmt.Errorf("jpa: view %s has no samples", pv.View)
	}
	return nil
}

// sampleRow builds the values execute holds for a sample entity: decoded
// columns, and the set unsorted with its size.
func sampleRow(m map[string]any, e Entity, link *Relation) object {
	value := object{}
	if e.TransientFlag != "" {
		value[e.TransientFlag] = false
	}
	for _, c := range e.Columns {
		raw := m[c.Property]
		switch {
		case raw == nil:
			value[c.JSON] = nil
		case c.Type == "java.lang.Integer":
			value[c.JSON] = int32(raw.(float64))
		case c.Type == "java.lang.Long":
			value[c.JSON] = int64(raw.(float64))
		case c.Type == "java.lang.Boolean":
			value[c.JSON] = raw.(bool)
		default:
			value[c.JSON] = raw.(string)
		}
	}
	if link != nil {
		children := []object{}
		for _, child := range m[link.JSON].([]any) {
			children = append(children, sampleRow(child.(map[string]any), link.Child, nil))
		}
		value[link.JSON] = children
		if link.Count != "" {
			value[link.Count] = len(children)
		}
	}
	return value
}
