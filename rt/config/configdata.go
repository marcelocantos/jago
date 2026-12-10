// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"regexp"
	"strings"
	"unicode/utf16"
)

// This file is Boot's ConfigDataEnvironment: the tree of contributors
// (the property sources that exist before any file, the initial imports
// from spring.config.location and friends, the documents they load), the
// three passes over it (no activation context, a context without
// profiles, a context with profiles), the profiles chosen between the
// second and third, and the checks made before the documents become
// property sources.

const (
	propLocation           = "spring.config.location"
	propAdditionalLocation = "spring.config.additional-location"
	propImport             = "spring.config.import"
	propOnNotFound         = "spring.config.on-not-found"
	propConfigName         = "spring.config.name"
	propActiveProfiles     = "spring.profiles.active"
	propDefaultProfiles    = "spring.profiles.default"
	propIncludeProfiles    = "spring.profiles.include"
	propProfileGroups      = "spring.profiles.group"
	propProfilesValidate   = "spring.profiles.validate"
	propCloudPlatform      = "spring.main.cloud-platform"
)

var defaultSearchLocations = []string{
	"optional:classpath:/;optional:classpath:/config/",
	"optional:file:./;optional:file:./config/;optional:file:./config/*/",
}

type importPhase int

const (
	beforeProfiles importPhase = iota
	afterProfiles
)

type contributorKind int

const (
	kindRoot contributorKind = iota
	kindInitialImport
	kindExisting
	kindUnboundImport
	kindBoundImport
	kindEmptyLocation
)

// contributor is a ConfigDataEnvironmentContributor.
type contributor struct {
	kind     contributorKind
	location *cdLocation
	resource *cdResource
	// fromProfileSpecificImport: loaded by resolveProfileSpecific.
	fromProfileSpecificImport bool
	src                       *source
	cp                        *cps
	props                     *configDataProps
	// profileSpecific is ConfigData.Option.PROFILE_SPECIFIC.
	profileSpecific bool
	ignoreImports   bool
	// fromImportProperty marks the initial import of spring.config.import.
	fromImportProperty bool
	children           [2][]*contributor
	hasChildren        [2]bool
}

// all is the contributor's iteration: the children after profile
// activation, then those before, each depth first, then itself.
func (c *contributor) all() []*contributor {
	var out []*contributor
	var walk func(*contributor)
	walk = func(x *contributor) {
		for _, ph := range []importPhase{afterProfiles, beforeProfiles} {
			for _, ch := range x.children[ph] {
				walk(ch)
			}
		}
		out = append(out, x)
	}
	walk(c)
	return out
}

func (c *contributor) imports() []string {
	if c.props == nil {
		return nil
	}
	return c.props.imports
}

// bootProfiles is Boot's Profiles.
type bootProfiles struct {
	active, defaults []string
}

func (p *bootProfiles) accepted() []string {
	if len(p.active) > 0 {
		return p.active
	}
	return p.defaults
}

func (p *bootProfiles) isAccepted(name string) bool {
	for _, a := range p.accepted() {
		if a == name {
			return true
		}
	}
	return false
}

// activationContext is a ConfigDataActivationContext.
type activationContext struct {
	cloudPlatform string // "" when none is active
	profiles      *bootProfiles
}

func (c *contributor) isActive(ctx *activationContext) (bool, error) {
	if c.kind == kindUnboundImport {
		return false, nil
	}
	if c.props == nil || c.props.activate == nil {
		return true, nil
	}
	return c.props.activate.isActive(ctx)
}

func (a *activation) isActive(ctx *activationContext) (bool, error) {
	if ctx == nil {
		return false, nil
	}
	platform := ctx.cloudPlatform
	if platform == "" {
		platform = "NONE"
	}
	if a.onCloudPlatform != "" && a.onCloudPlatform != platform {
		return false, nil
	}
	if len(a.onProfile) == 0 {
		return true, nil
	}
	if ctx.profiles == nil {
		return false, nil
	}
	m, err := parseProfiles(a.onProfile)
	if err != nil {
		return false, err
	}
	return m(ctx.profiles.isAccepted), nil
}

// configData is the state of one ConfigDataEnvironment.
type configData struct {
	l    *loader
	env  *propertySources
	root *contributor
	// the importer's memory
	loaded            map[string]bool
	loadedLocations   map[string]bool
	optionalLocations map[string]bool
	// ignoreNotFound is spring.config.on-not-found=ignore.
	ignoreNotFound bool
	// depth guards placeholder resolution that binds other documents.
	depth int
}

const maxBindingDepth = 64

// newConfigData is the ConfigDataEnvironment constructor.
func newConfigData(l *loader, env *propertySources) (*configData, error) {
	d := &configData{l: l, env: env, loaded: map[string]bool{}, loadedLocations: map[string]bool{}, optionalLocations: map[string]bool{}}
	initial := env.binder()
	v, err := initial.bind(mustName(propOnNotFound), target{kind: tEnum, enum: []string{"FAIL", "IGNORE"}, label: "org.springframework.boot.context.config.ConfigDataNotFoundAction"}, nil)
	if err != nil {
		return nil, err
	}
	d.ignoreNotFound = v == "IGNORE"
	// The standard resolver reads spring.config.name when it is created.
	l.configNames = []string{"application"}
	names, err := initial.bind(mustName(propConfigName), targetList, nil)
	if err != nil {
		return nil, err
	}
	if names != nil {
		l.configNames = names.([]string)
	}
	for _, n := range l.configNames {
		if strings.Contains(n, "*") {
			return nil, errorf("Config name '%s' cannot contain '*'", n)
		}
	}
	var contributors []*contributor
	var defaults *source
	for _, s := range env.list {
		if s.name == "defaultProperties" {
			defaults = s
			continue
		}
		contributors = append(contributors, existing(s))
	}
	type initialProp struct {
		name       string
		def        []string
		individual bool
	}
	for _, ip := range []initialProp{{propImport, nil, false}, {propAdditionalLocation, nil, true}, {propLocation, defaultSearchLocations, true}} {
		v, err := initial.bind(mustName(ip.name), targetList, nil)
		if err != nil {
			return nil, err
		}
		locs := ip.def
		if v != nil {
			locs = v.([]string)
		}
		if ip.individual {
			for i := len(locs) - 1; i >= 0; i-- {
				contributors = append(contributors, initialImport([]string{locs[i]}, false))
			}
		} else if len(locs) > 0 {
			contributors = append(contributors, initialImport(locs, true))
		}
	}
	if defaults != nil {
		contributors = append(contributors, existing(defaults))
	}
	d.root = &contributor{kind: kindRoot}
	d.root.children[beforeProfiles] = contributors
	d.root.hasChildren[beforeProfiles] = true
	return d, nil
}

func existing(s *source) *contributor {
	c := &contributor{kind: kindExisting, src: s}
	if s.kind != kindAttached {
		c.cp = s.configurationPropertySource()
	}
	return c
}

func initialImport(locs []string, fromImportProperty bool) *contributor {
	p := &configDataProps{}
	for _, l := range locs {
		if isNotEmptyLocation(l) {
			p.imports = append(p.imports, l)
		}
	}
	return &contributor{kind: kindInitialImport, props: p, fromImportProperty: fromImportProperty}
}

// processAndApply is ConfigDataEnvironment.processAndApply. It returns the
// config data sources (highest precedence first) and the profiles.
func (d *configData) processAndApply() ([]*source, *bootProfiles, error) {
	if err := d.processImports(nil); err != nil {
		return nil, nil, err
	}
	ctx, err := d.createActivationContext()
	if err != nil {
		return nil, nil, err
	}
	if err := d.processImports(ctx); err != nil {
		return nil, nil, err
	}
	profiles, err := d.profiles(ctx)
	if err != nil {
		return nil, nil, err
	}
	ctx = &activationContext{cloudPlatform: ctx.cloudPlatform, profiles: profiles}
	if err := d.processImports(ctx); err != nil {
		return nil, nil, err
	}
	return d.apply(ctx)
}

// processImports is ConfigDataEnvironmentContributors.withProcessedImports.
func (d *configData) processImports(ctx *activationContext) error {
	phase := beforeProfiles
	if ctx != nil && ctx.profiles != nil {
		phase = afterProfiles
	}
	for {
		var next *contributor
		for _, c := range d.root.all() {
			if c.kind == kindUnboundImport {
				next = c
				break
			}
			active, err := c.isActive(ctx)
			if err != nil {
				return err
			}
			if active && len(c.imports()) > 0 && !c.hasChildren[phase] {
				next = c
				break
			}
		}
		if next == nil {
			return nil
		}
		if next.kind == kindUnboundImport {
			props, err := d.boundProperties(next, ctx)
			if err != nil {
				return err
			}
			next.props = props
			next.kind = kindBoundImport
			continue
		}
		// A location in spring.config.location and additional-location
		// keeps the behaviour recorded before imports were implemented; an
		// import (a document's, or the spring.config.import property's) has
		// its kinds checked.
		isImport := next.kind != kindInitialImport || next.fromImportProperty
		children, err := d.resolveAndLoad(ctx, next.resource, next.imports(), isImport)
		if err != nil {
			return err
		}
		next.children[phase] = children
		next.hasChildren[phase] = true
		if phase == afterProfiles {
			next.moveProfileSpecific()
		}
	}
}

// moveProfileSpecific is ConfigDataEnvironmentContributor.moveProfileSpecific,
// run when the contributor has just received its children for the phase
// after profile activation: the profile-specific resources that its
// before-activation children (the documents it imported) found for their
// own imports move up to this contributor, in front of the children it
// just got, and lose the option. So a profile variant of an imported file
// takes precedence over the profile variants of the file that imported it.
func (c *contributor) moveProfileSpecific() {
	before := c.children[beforeProfiles]
	any := false
	for _, b := range before {
		for _, ph := range []importPhase{beforeProfiles, afterProfiles} {
			for _, ch := range b.children[ph] {
				any = any || ch.profileSpecific
			}
		}
	}
	if !any {
		return
	}
	var moved []*contributor
	for _, b := range before {
		for _, ph := range []importPhase{beforeProfiles, afterProfiles} {
			var kept []*contributor
			for _, ch := range b.children[ph] {
				if ch.profileSpecific {
					ch.profileSpecific = false
					moved = append(moved, ch)
				} else {
					kept = append(kept, ch)
				}
			}
			b.children[ph] = kept
		}
		// withChildren for the after phase runs the same step on b.
		b.moveProfileSpecific()
	}
	c.children[afterProfiles] = append(moved, c.children[afterProfiles]...)
}

// boundProperties is withBoundProperties: the document's spring.config.*
// bound from itself, placeholders resolved against every contributor.
func (d *configData) boundProperties(c *contributor, ctx *activationContext) (*configDataProps, error) {
	b := &binder{sources: []*cps{c.cp}, resolve: d.placeholders(ctx, c, true)}
	v, err := b.bind(mustName("spring.config"), target{kind: tConfigData, label: "org.springframework.boot.context.config.ConfigDataProperties"}, func(*cpName, any) error { return nil })
	if err != nil || v == nil {
		return nil, err
	}
	p := v.(*configDataProps)
	if c.ignoreImports {
		p = &configDataProps{activate: p.activate}
	}
	return p, nil
}

// activeFor is the placeholder resolver's isActive: an unbound document
// is bound on the spot to find out.
func (d *configData) activeFor(c, self *contributor, ctx *activationContext) (bool, error) {
	if c == self {
		return true, nil
	}
	if c.kind != kindUnboundImport {
		return c.isActive(ctx)
	}
	if d.depth >= maxBindingDepth {
		return false, errorf("placeholders in config data documents refer to each other too deeply (Boot overflows its stack)")
	}
	d.depth++
	defer func() { d.depth-- }()
	props, err := d.boundProperties(c, ctx)
	if err != nil {
		return false, err
	}
	tmp := *c
	tmp.props, tmp.kind = props, kindBoundImport
	return tmp.isActive(ctx)
}

// placeholders is ConfigDataEnvironmentContributorPlaceholdersResolver
// (unresolvable placeholders stay as written).
func (d *configData) placeholders(ctx *activationContext, self *contributor, failOnInactive bool) func(pval) (pval, error) {
	lookup := func(key string) (string, bool, error) {
		var result *pval
		for _, c := range d.root.all() {
			if c.src == nil {
				continue
			}
			v, ok := c.src.get(key)
			if ok {
				active, err := d.activeFor(c, self, ctx)
				if err != nil {
					return "", false, err
				}
				if !active {
					if failOnInactive {
						return "", false, &InactiveAccessError{Source: c.src.name, Resource: resourceName(c), Property: key}
					}
					ok = false
				}
			}
			if result == nil && ok {
				result = &v
			}
		}
		if result == nil {
			return "", false, nil
		}
		s, err := result.use()
		return s, err == nil, err
	}
	return func(v pval) (pval, error) {
		r := &placeholderResolver{lookup: lookup, lenient: true}
		s, err := r.resolve(v.s, nil)
		if err != nil {
			return pval{}, err
		}
		return str(s), nil
	}
}

func resourceName(c *contributor) string {
	if c.resource == nil {
		return ""
	}
	return c.resource.String()
}

// binderFor is ConfigDataEnvironmentContributors.getBinder.
func (d *configData) binderFor(ctx *activationContext, failOnInactive bool) (*binder, error) {
	b := &binder{resolve: d.placeholders(ctx, nil, failOnInactive)}
	for _, c := range d.root.all() {
		if c.cp == nil {
			continue
		}
		if !failOnInactive {
			active, err := c.isActive(ctx)
			if err != nil {
				return nil, err
			}
			if !active {
				continue
			}
		}
		b.sources = append(b.sources, c.cp)
	}
	if failOnInactive {
		b.handler = func(name *cpName, _ any) error {
			for _, c := range d.root.all() {
				active, err := c.isActive(ctx)
				if err != nil {
					return err
				}
				if active || c.cp == nil {
					continue
				}
				if _, ok := c.cp.property(name); ok {
					return &InactiveAccessError{Source: c.src.name, Resource: resourceName(c), Property: name.String()}
				}
			}
			return nil
		}
	}
	return b, nil
}

// createActivationContext reads the cloud platform: enforced by
// spring.main.cloud-platform anywhere read so far, else as detected from
// the environment.
func (d *configData) createActivationContext() (*activationContext, error) {
	b, err := d.binderFor(nil, true)
	if err != nil {
		return nil, err
	}
	v, err := b.bind(mustName(propCloudPlatform), targetString, nil)
	if err != nil {
		return nil, err
	}
	if v != nil {
		for _, p := range cloudPlatforms {
			if strings.EqualFold(p, v.(string)) {
				return &activationContext{cloudPlatform: p}, nil
			}
		}
	}
	p, err := activeCloudPlatform(d.env)
	if err != nil {
		return nil, err
	}
	return &activationContext{cloudPlatform: p}, nil
}

// resolveAndLoad is ConfigDataImporter.resolveAndLoad followed by
// asContributors. parent is the resource of the document that declares the
// imports; isImport is false for the locations of spring.config.location
// and additional-location.
func (d *configData) resolveAndLoad(ctx *activationContext, parent *cdResource, imports []string, isImport bool) ([]*contributor, error) {
	var profiles []string
	hasProfiles := ctx != nil && ctx.profiles != nil
	if hasProfiles {
		profiles = ctx.profiles.accepted()
	}
	var candidates []resolution
	for _, s := range imports {
		loc := locationOf(s)
		if isImport {
			if err := refuseLocationKind(loc); err != nil {
				return nil, err
			}
		}
		rs, err := d.l.resolve(loc, parent, profiles, hasProfiles)
		if nf, ok := err.(*notFoundError); ok {
			if err := d.handleNotFound(loc, nil, nf); err != nil {
				return nil, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, rs...)
	}
	var out []*contributor
	for i := len(candidates) - 1; i >= 0; i-- {
		c := candidates[i]
		key := c.res.key(d.l.dir)
		if c.res.isOptional() {
			d.optionalLocations[c.loc.value] = true
		}
		if d.loaded[key] {
			d.loadedLocations[c.loc.value] = true
			continue
		}
		docs, err := d.l.load(c.res)
		if nf, ok := err.(*notFoundError); ok {
			if err := d.handleNotFound(c.loc, c.res, nf); err != nil {
				return nil, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		d.loaded[key] = true
		d.loadedLocations[c.loc.value] = true
		loc := c.loc
		if len(docs) == 0 {
			out = append(out, &contributor{kind: kindEmptyLocation, location: &loc, fromProfileSpecificImport: c.profileSpecific, ignoreImports: true})
			continue
		}
		for j := len(docs) - 1; j >= 0; j-- {
			out = append(out, &contributor{
				kind: kindUnboundImport, location: &loc, resource: c.res,
				fromProfileSpecificImport: c.profileSpecific,
				src:                       docs[j], cp: docs[j].configurationPropertySource(),
				profileSpecific: c.res.ref != nil && c.res.ref.hasProfile,
			})
		}
	}
	return out, nil
}

// importScheme is the prefix a location resolver of a library recognises
// ("aws-parameterstore:", "sm://", "vault:"). It is wider than Boot's
// URL_PREFIX, which has no "-": Boot's standard resolver would read
// "aws-parameterstore:/x" as a relative path, which is not what a service
// that imports it means.
var importScheme = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.*_-]*):`)

// resolvedSchemes are the schemes of an import this package resolves, or
// refuses with a name of its own further on (config trees, URL locations,
// wildcard class path locations). Any other scheme names a kind of
// location whose resolver comes from a library (a secret store, a
// configuration server, ...): Boot with that library resolves it, Boot
// without it treats the text as a file name. Neither is reproduced.
var resolvedSchemes = map[string]bool{
	"classpath": true, "classpath*": true, "file": true, "env": true, "configtree": true,
	"http": true, "https": true, "ftp": true, "jar": true, "jrt": true, "jmod": true, "mailto": true,
}

// refuseLocationKind refuses an import of a kind this package does not
// implement, by name.
func refuseLocationKind(loc cdLocation) error {
	for _, part := range loc.split() {
		v := strings.TrimPrefix(part.value, "resource:")
		if m := importScheme.FindStringSubmatch(v); m != nil && !resolvedSchemes[strings.ToLower(m[1])] {
			return unsupported(propImport, "the location "+part.String()+": a resolver for "+m[1]+": comes from a library (only plain, file:, classpath: and env: locations are imported)")
		}
	}
	return nil
}

func (d *configData) handleNotFound(loc cdLocation, res *cdResource, err *notFoundError) error {
	if loc.optional || d.ignoreNotFound || (res != nil && res.isOptional()) {
		return nil
	}
	if res != nil {
		return errorf("Config data resource '%s' via location '%s' cannot be found", res, loc)
	}
	return err
}

// profiles is withProfiles: the includes of every document, then Boot's
// Profiles over a binder that reads documents that do not apply too.
func (d *configData) profiles(ctx *activationContext) (*bootProfiles, error) {
	b, err := d.binderFor(ctx, true)
	if err != nil {
		return nil, err
	}
	var includes []string
	include := mustName(propIncludeProfiles)
	for _, c := range d.root.all() {
		if c.cp == nil {
			continue
		}
		one := &binder{sources: []*cps{c.cp}, resolve: d.placeholders(ctx, nil, true)}
		validate, err := profilesValidate(one)
		if err != nil {
			return nil, err
		}
		v, err := one.bind(include, targetList, validateProfiles(validate))
		if err != nil {
			return nil, err
		}
		if v == nil {
			continue
		}
		active, err := c.isActive(ctx)
		if err != nil {
			return nil, err
		}
		if !active {
			for _, n := range []*cpName{include, include.appendIndex(0)} {
				if _, ok := c.cp.property(n); ok {
					return nil, &InactiveAccessError{Source: c.src.name, Resource: resourceName(c), Property: n.String()}
				}
			}
		}
		includes = appendUnique(includes, v.([]string)...)
	}
	validate, err := profilesValidate(b)
	if err != nil {
		return nil, err
	}
	if err := checkProfiles(validate, includes); err != nil {
		return nil, err
	}
	groups := &orderedMulti{vals: map[string][]string{}}
	if v, err := b.bind(mustName(propProfileGroups), targetMultiMap, validateProfiles(validate)); err != nil {
		return nil, err
	} else if v != nil {
		groups = v.(*orderedMulti)
	}
	active, err := d.profilesOf(b, validate, propActiveProfiles, nil)
	if err != nil {
		return nil, err
	}
	defaults, err := d.profilesOf(b, validate, propDefaultProfiles, []string{"default"})
	if err != nil {
		return nil, err
	}
	return &bootProfiles{
		active:   expandProfiles(appendUnique(append([]string(nil), includes...), active...), groups),
		defaults: expandProfiles(appendUnique(nil, defaults...), groups),
	}, nil
}

// profilesOf is Profiles.getProfiles: the property as the environment has
// it is checked (its placeholders must resolve, its names must be valid),
// and the binder's value is used.
func (d *configData) profilesOf(b *binder, validate bool, property string, def []string) ([]string, error) {
	v, found, err := d.env.getProperty(property, true)
	if err != nil {
		return nil, err
	}
	if found && v != "" {
		set := appendUnique(nil, delimitedList(trimAllWhitespace(v), ",")...)
		if err := checkProfiles(validate, set); err != nil {
			return nil, errorf("Invalid profile property value found in Environment under '%s': %w", property, err)
		}
	}
	if found && hasText(v) {
		for _, p := range delimitedList(trimAllWhitespace(v), ",") {
			if err := validateProfile(p); err != nil {
				return nil, err
			}
		}
	}
	bound, err := b.bind(mustName(property), targetSet, validateProfiles(validate))
	if err != nil {
		return nil, err
	}
	if bound == nil {
		return def, nil
	}
	return bound.([]string), nil
}

// profilesValidate is ProfilesValidator.get: spring.profiles.validate.
func profilesValidate(b *binder) (bool, error) {
	v, err := b.bind(mustName(propProfilesValidate), targetBool, nil)
	if err != nil {
		return false, err
	}
	return v == nil || v.(bool), nil
}

// validateProfiles is ProfilesValidator as a bind handler.
func validateProfiles(validate bool) bindHandler {
	return func(_ *cpName, result any) error {
		switch r := result.(type) {
		case string:
			return checkProfiles(validate, []string{r})
		case []string:
			return checkProfiles(validate, r)
		case *orderedMulti:
			for _, k := range r.keys {
				if err := checkProfiles(validate, r.vals[k]); err != nil {
					return err
				}
			}
		}
		return nil
	}
}

// checkProfiles is ProfilesValidator.validate: letters, digits and
// "-_.+@", starting and ending with a letter or digit (per UTF-16 unit,
// so a character outside the BMP never passes).
func checkProfiles(validate bool, profiles []string) error {
	if !validate {
		return nil
	}
	for _, p := range profiles {
		if !hasText(p) {
			return errorf("Invalid empty profile")
		}
		units := utf16.Encode([]rune(p))
		for i := 0; i < len(units); i++ {
			cp := rune(units[i])
			if utf16.IsSurrogate(cp) && cp < 0xDC00 && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
				cp = utf16.DecodeRune(cp, rune(units[i+1]))
			}
			letterOrDigit := !utf16.IsSurrogate(cp) && javaLetterOrDigit(cp)
			if !letterOrDigit && !strings.ContainsRune("-_.+@", cp) {
				return errorf("Profile '%s' must contain a letter, digit or allowed char ('-', '_', '.', '+', '@')", p)
			}
			if !((i > 0 && i < len(units)-1) || letterOrDigit) {
				return errorf("Profile '%s' must start and end with a letter or digit", p)
			}
		}
	}
	return nil
}

// validateProfile is AbstractEnvironment.validateProfile.
func validateProfile(p string) error {
	if !hasText(p) {
		return errorf("Invalid profile [%s]: must contain text", p)
	}
	if p[0] == '!' {
		return errorf("Invalid profile [%s]: must not begin with ! operator", p)
	}
	return nil
}

func appendUnique(list []string, items ...string) []string {
	for _, it := range items {
		dup := false
		for _, o := range list {
			dup = dup || o == it
		}
		if !dup {
			list = append(list, it)
		}
	}
	return list
}

// expandProfiles is Profiles.expandProfiles: each profile followed by its
// group's members, depth first, each once.
func expandProfiles(profiles []string, groups *orderedMulti) []string {
	var stack []string
	for i := len(profiles) - 1; i >= 0; i-- {
		stack = append(stack, profiles[i])
	}
	var out []string
	seen := map[string]bool{}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		out = append(out, cur)
		members := groups.vals[cur]
		for i := len(members) - 1; i >= 0; i-- {
			stack = append(stack, members[i])
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// invalidProperty is the start of InvalidConfigDataPropertyException's
// message: the location is named only when the property came from a resource.
func invalidProperty(name, resource string) string {
	if resource == "" {
		return "Property '" + name + "'"
	}
	return "Property '" + name + "' imported from location '" + resource + "'"
}

// apply is applyToEnvironment: the checks, then the documents that apply
// as property sources in contributor order.
func (d *configData) apply(ctx *activationContext) ([]*source, *bootProfiles, error) {
	all := d.root.all()
	invalid := []string{"spring.profiles", "spring.profiles[0]"}
	specific := []string{propIncludeProfiles, propIncludeProfiles + "[0]", propActiveProfiles, propActiveProfiles + "[0]", propDefaultProfiles, propDefaultProfiles + "[0]"}
	for _, c := range all {
		if c.cp == nil {
			continue
		}
		for _, n := range invalid {
			if _, ok := c.cp.property(mustName(n)); ok {
				return nil, nil, errorf("%s is invalid and should be replaced with 'spring.config.activate.on-profile'", invalidProperty(n, resourceName(c)))
			}
		}
		if c.fromProfileSpecificImport {
			for _, n := range specific {
				if _, ok := c.cp.property(mustName(n)); ok {
					return nil, nil, errorf("%s is invalid in a profile specific resource", invalidProperty(n, resourceName(c)))
				}
			}
		}
	}
	var mandatory []string
	for _, c := range all {
		active, err := c.isActive(ctx)
		if err != nil {
			return nil, nil, err
		}
		if !active {
			continue
		}
		for _, imp := range c.imports() {
			if loc := locationOf(imp); !loc.optional {
				mandatory = appendUnique(mandatory, loc.value)
			}
		}
	}
	for _, m := range mandatory {
		used := d.loadedLocations[m] || d.optionalLocations[m]
		for _, c := range all {
			used = used || (c.location != nil && c.location.value == m)
		}
		if !used && !d.ignoreNotFound {
			return nil, nil, errorf("Config data location '%s' cannot be found", m)
		}
	}
	var sources []*source
	for _, c := range all {
		if c.kind != kindBoundImport || c.src == nil {
			continue
		}
		active, err := c.isActive(ctx)
		if err != nil {
			return nil, nil, err
		}
		if active {
			sources = append(sources, c.src)
		}
	}
	for _, p := range ctx.profiles.defaults {
		if err := validateProfile(p); err != nil {
			return nil, nil, err
		}
	}
	for _, p := range ctx.profiles.active {
		if err := validateProfile(p); err != nil {
			return nil, nil, err
		}
	}
	return sources, ctx.profiles, nil
}
