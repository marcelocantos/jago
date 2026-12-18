// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package frontend

import (
	"fmt"
	"os"
	"path/filepath"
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
// refused by name. A processor option (-Akey=value) whose value is a
// path must name it absolutely and it must exist, so that it can be
// hashed. JDK_JAVAC_OPTIONS, which javac reads by itself, is refused too.
func CheckJavacArgs(args []string) ([]OptionFile, error) {
	if v := os.Getenv("JDK_JAVAC_OPTIONS"); strings.TrimSpace(v) != "" {
		return nil, fmt.Errorf("JDK_JAVAC_OPTIONS is set (%q): javac adds it to every compile and the build identity does not cover it; unset it and put the options the application needs in javac_args", v)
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
			key, value, ok := strings.Cut(a, "=")
			if !ok {
				continue
			}
			// A bare word is a value unless a file of that name is
			// there for a processor to open.
			if !strings.ContainsAny(value, `/\`) && value != "." && value != ".." {
				if st, err := os.Stat(value); err != nil || !st.Mode().IsRegular() {
					continue
				}
			}
			for _, p := range filepath.SplitList(value) {
				if _, err := os.Stat(p); !filepath.IsAbs(p) || err != nil {
					return nil, fmt.Errorf("javac_args: %s: %q is not the absolute path of a file or directory that is there, so the build identity cannot hash what a processor would read from it", a, p)
				}
				files = append(files, OptionFile{Arg: i, Option: key + "=", Path: p})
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
