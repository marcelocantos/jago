// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import (
	"regexp"
	"unicode/utf8"
)

// Tags of org.yaml.snakeyaml.nodes.Tag.
const (
	tagPrefix    = "tag:yaml.org,2002:"
	tagYAML      = tagPrefix + "yaml"
	tagMerge     = tagPrefix + "merge"
	tagSet       = tagPrefix + "set"
	tagPairs     = tagPrefix + "pairs"
	tagOmap      = tagPrefix + "omap"
	tagBinary    = tagPrefix + "binary"
	tagInt       = tagPrefix + "int"
	tagFloat     = tagPrefix + "float"
	tagTimestamp = tagPrefix + "timestamp"
	tagBool      = tagPrefix + "bool"
	tagNull      = tagPrefix + "null"
	tagStr       = tagPrefix + "str"
	tagSeq       = tagPrefix + "seq"
	tagMap       = tagPrefix + "map"
)

// The Java patterns are written ^(?:...)$ and applied with Matcher.matches(),
// which requires the whole string to match; \A(?:...)\z says the same in RE2.
// Every alternative uses only constructs RE2 and Java agree on (ASCII
// classes, groups, alternation, greedy quantifiers).
var (
	reBool = regexp.MustCompile(`\A(?:yes|Yes|YES|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF)\z`)

	reFloat = regexp.MustCompile(`\A(` +
		`[-+]?(?:[0-9][0-9_]*)\.[0-9_]*(?:[eE][-+]?[0-9]+)?` +
		`|[-+]?(?:[0-9][0-9_]*)(?:[eE][-+]?[0-9]+)` +
		`|[-+]?\.[0-9_]+(?:[eE][-+]?[0-9]+)?` +
		`|[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*` +
		`|[-+]?\.(?:inf|Inf|INF)` +
		`|\.(?:nan|NaN|NAN)` +
		`)\z`)

	reInt = regexp.MustCompile(`\A(?:` +
		`[-+]?0b_*[0-1][0-1_]*` +
		`|[-+]?0_*[0-7][0-7_]*` +
		`|[-+]?(?:0|[1-9][0-9_]*)` +
		`|[-+]?0x_*[0-9a-fA-F][0-9a-fA-F_]*` +
		`|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+` +
		`)\z`)

	reMerge = regexp.MustCompile(`\A(?:<<)\z`)
	reNull  = regexp.MustCompile(`\A(?:~|null|Null|NULL| )\z`)
	reEmpty = regexp.MustCompile(`\A\z`)

	reTimestamp = regexp.MustCompile(`\A(?:[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]|[0-9][0-9][0-9][0-9]-[0-9][0-9]?-[0-9][0-9]?(?:[Tt]|[ \t]+)[0-9][0-9]?:[0-9][0-9]:[0-9][0-9](?:\.[0-9]*)?(?:[ \t]*(?:Z|[-+][0-9][0-9]?(?::[0-9][0-9])?))?)\z`)

	reValue = regexp.MustCompile(`\A(?:=)\z`)
	reYAML  = regexp.MustCompile(`\A(?:!|&|\*)\z`)
)

type resolverTuple struct {
	tag   string
	re    *regexp.Regexp
	limit int // maximum value length in UTF-16 units
}

// resolver is Resolver (with Boot's NoTimestampResolver when timestamps are
// off). byFirst is yamlImplicitResolvers: keyed by first character, with the
// Java null key (also the '\0' key, which Resolver maps to null) in nullKey.
type resolver struct {
	byFirst map[rune][]resolverTuple
	nullKey []resolverTuple
}

func newResolver(implicitTimestamps bool) *resolver {
	r := &resolver{byFirst: map[rune][]resolverTuple{}}
	r.add(tagBool, reBool, "yYnNtTfFoO", 10)
	// INT must be before FLOAT because the regular expression for FLOAT
	// matches INT (SnakeYAML issue 130).
	r.add(tagInt, reInt, "-+0123456789", 1024)
	r.add(tagFloat, reFloat, "-+0123456789.", 1024)
	r.add(tagMerge, reMerge, "<", 10)
	r.add(tagNull, reNull, "~nN\x00", 10)
	r.addNull(tagNull, reEmpty, 10)
	if implicitTimestamps {
		r.add(tagTimestamp, reTimestamp, "0123456789", 50)
	}
	// The following implicit resolver is only for documentation purposes in
	// SnakeYAML: plain scalars cannot start with '!', '&', or '*'.
	r.add(tagYAML, reYAML, "!&*", 10)
	return r
}

func (r *resolver) addNull(tag string, re *regexp.Regexp, limit int) {
	r.nullKey = append(r.nullKey, resolverTuple{tag, re, limit})
}

func (r *resolver) add(tag string, re *regexp.Regexp, first string, limit int) {
	for _, c := range first {
		if c == 0 {
			// special case: for null
			r.addNull(tag, re, limit)
			continue
		}
		r.byFirst[c] = append(r.byFirst[c], resolverTuple{tag, re, limit})
	}
}

// resolveScalar is Resolver.resolve(NodeId.scalar, value, implicit).
func (r *resolver) resolveScalar(value string, implicit bool) string {
	if implicit {
		var list []resolverTuple
		if value != "" {
			// value.charAt(0) is a UTF-16 unit: supplementary characters
			// never match a key.
			first, _ := utf8.DecodeRuneInString(value)
			if first < 0x10000 {
				list = r.byFirst[first]
			}
		}
		// For an empty value SnakeYAML looks up key '\0', which is never
		// registered (it is stored under null), so only the null list applies.
		n := utf16Len(value)
		for _, v := range list {
			if n <= v.limit && v.re.MatchString(value) {
				return v.tag
			}
		}
		for _, v := range r.nullKey {
			if n <= v.limit && v.re.MatchString(value) {
				return v.tag
			}
		}
	}
	return tagStr
}
