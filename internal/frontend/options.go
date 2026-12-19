// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package frontend

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// javac options jago passes on, which give javac no input of their own:
// the flags, the flags with an attached value, and the options that
// take the next argument.
var (
	javacFlags    = map[string]bool{"-parameters": true, "-g": true, "-deprecation": true, "-nowarn": true, "-Werror": true, "--enable-preview": true, "-proc:full": true, "-proc:none": true, "-Xlint": true}
	javacPrefixes = []string{"-g:", "-Xlint:"}
	javacOperands = map[string]bool{"-processor": true, "-encoding": true, "-source": true, "-target": true, "--release": true, "-Xmaxerrs": true, "-Xmaxwarns": true, "--add-exports": true, "--add-reads": true, "--add-modules": true}
)

// processorOptions are the annotation-processor options jago passes on,
// and for each whether its value names files the processor reads. It is a
// table, never a guess from the value: an option that is not here is
// refused by name.
var processorOptions = map[string]optionKind{
	// MapStruct 1.6 (@SupportedOptions of its MappingProcessor).
	"mapstruct.suppressGeneratorTimestamp":          scalarOption,
	"mapstruct.suppressGeneratorVersionInfoComment": scalarOption,
	"mapstruct.unmappedTargetPolicy":                scalarOption,
	"mapstruct.unmappedSourcePolicy":                scalarOption,
	"mapstruct.defaultComponentModel":               scalarOption,
	"mapstruct.defaultInjectionStrategy":            scalarOption,
	"mapstruct.disableBuilders":                     scalarOption,
	"mapstruct.verbose":                             scalarOption,
	"mapstruct.nullValueIterableMappingStrategy":    scalarOption,
	"mapstruct.nullValueMapMappingStrategy":         scalarOption,
	// Spring Boot's configuration processor: comma-separated directories.
	"org.springframework.boot.configurationprocessor.additionalMetadataLocations": pathsOption,
}

type optionKind int

const (
	scalarOption optionKind = iota // the value names no file
	pathsOption                    // comma-separated files or directories
)

// javaVariables are read by javac, or by the JVM it runs on, by itself.
var javaVariables = []string{"JDK_JAVAC_OPTIONS", "JAVA_TOOL_OPTIONS", "_JAVA_OPTIONS"}

// OptionFile is a file or directory a javac argument names, which the
// processors it is given to can read.
type OptionFile struct {
	// Arg is the index of the argument in the list; Option the text
	// before the path ("-Akey=").
	Arg    int
	Option string
	Path   string
}

// CheckJavacArgs is what jago accepts as javac_args, and returns the
// files they name. Default-deny: javac has many ways to be handed input
// (processor, module, source and boot paths, argument files, further
// sources, launcher options), and one the build identity does not hash
// would let two builds share an identity, so what is not known here is
// refused by name. A processor option is one of processorOptions, and a
// path it names is absolute and exists, so that it can be hashed. The
// javaVariables are refused too.
func CheckJavacArgs(args []string) ([]OptionFile, error) {
	for _, name := range javaVariables {
		if v := os.Getenv(name); strings.TrimSpace(v) != "" {
			return nil, fmt.Errorf("%s is set (%q): javac or its JVM reads it on every compile and the build identity does not cover it; unset it and put the options the application needs in javac_args", name, v)
		}
	}
	var files []OptionFile
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case javacFlags[a] || hasAnyPrefix(a, javacPrefixes):
		case javacOperands[a]:
			if i+1 == len(args) {
				return nil, fmt.Errorf("javac_args: %s has no value", a)
			}
			i++
		case strings.HasPrefix(a, "-A") && len(a) > 2:
			key, value, ok := strings.Cut(a[2:], "=")
			kind, known := processorOptions[key]
			if !known {
				return nil, fmt.Errorf("javac_args: %s: jago does not know whether the processor option %s names files, so the build identity cannot cover what a processor would read; add it to the processorOptions table to pass it on (jago currently passes on %s)", a, key, strings.Join(slices.Sorted(maps.Keys(processorOptions)), ", "))
			}
			if kind == scalarOption {
				continue
			}
			if !ok {
				return nil, fmt.Errorf("javac_args: %s names no path", a)
			}
			for _, p := range strings.Split(value, ",") {
				if _, err := os.Stat(p); !filepath.IsAbs(p) || err != nil {
					return nil, fmt.Errorf("javac_args: %s: %q is not the absolute path of a file or directory that is there, so the build identity cannot hash what a processor would read from it", a, p)
				}
				files = append(files, OptionFile{Arg: i, Option: "-A" + key + "=", Path: p})
			}
		default:
			hint := ""
			if strings.HasPrefix(a, "-processorpath") || strings.HasPrefix(a, "--processor-path") {
				hint = "; list the annotation processors in classpath_file"
			}
			return nil, fmt.Errorf("javac_args: %s is not an option jago knows: it could give javac an input the build identity does not cover%s", a, hint)
		}
	}
	return files, nil
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
