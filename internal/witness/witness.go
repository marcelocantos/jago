// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package witness boots the real application on the JVM at build time
// and reads back what Spring decided for one configuration: the beans
// it registered, each condition's outcome, the handler mappings and
// the security filter chains. Real Spring is a witness to what was
// selected; it is not the specification of the output
// (docs/design/principles.md section 1).
package witness

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
)

// The witness's Java sources. java/ is always compiled; mvc/ when the
// application has Spring MVC and Jakarta Validation. Compile each Jackson
// backend present so the witness can select the one MVC uses at runtime.
//
//go:embed java mvc jackson2 jackson3 validation
var source embed.FS

// Facts is what one witness boot reported.
type Facts struct {
	Scheduled *Scheduled `json:"scheduled,omitempty"`
	// Lifecycle is nil for recordings made before lifecycle observation.
	Lifecycle  *Lifecycle              `json:"lifecycle,omitempty"`
	Beans      map[string]Bean         `json:"beans"`
	Conditions map[string]SourceResult `json:"conditions"`
	Exclusions []string                `json:"exclusions"`
	Mappings   []Mapping               `json:"mappings"`
	Chains     []Chain                 `json:"security_chains"`
	// BeanProperties are Spring's property descriptors of each concrete
	// application class (BeanUtils.getPropertyDescriptors), by binary
	// name: what rt/jdbc's bean-based parameter sources and row mappers
	// read and write. Nil in facts that predate it;
	// BeanPropertiesError says why the witness could not read them.
	BeanProperties      map[string]*BeanProps `json:"bean_properties"`
	BeanPropertiesError string                `json:"bean_properties_error"`
	Profiles            []string              `json:"active_profiles"`
	Sources             []string              `json:"property_sources"`
	Properties          map[string]string     `json:"properties"`
	DefaultProfiles     []string              `json:"default_profiles"`

	// MVC, JSON and Validation are the dumps rt/web and rt/json read
	// (their README sections "For the witness"), as the witness wrote
	// them; null when the application has no Spring MVC.
	MVC        json.RawMessage `json:"mvc"`
	JSON       json.RawMessage `json:"json"`
	Validation json.RawMessage `json:"validation"`
	// JSONErrors are body types Jackson could not describe, with why;
	// DumpErrors say why a dump is missing.
	JSONErrors map[string]string `json:"json_errors"`
	DumpErrors map[string]string `json:"dump_errors"`

	// JarSHA256 identifies the jar the facts were made from, and Config
	// names the reference configuration: a build refuses facts made from
	// another jar.
	JarSHA256 string `json:"jar_sha256"`
	Config    string `json:"config"`
	// Args are the application arguments of the boot, so that the same
	// configuration can be rebuilt (jago wiringcheck).
	Args []string `json:"args"`
}

// Scheduled is a snapshot of registrations, including distinct handles
// for repeated schedules. A nil snapshot means the boot predates it.
type Scheduled struct {
	Holders  []string        `json:"holders"`
	Tasks    []ScheduledTask `json:"tasks"`
	Problems []string        `json:"problems"`
}

type ScheduledMethod struct {
	Class      string `json:"class"`
	Method     string `json:"method"`
	Descriptor string `json:"descriptor"`
}

type ScheduledTask struct {
	ScheduledMethod
	// Kind is empty for method registrations, including older recordings.
	Kind   string `json:"kind,omitempty"`
	Holder string `json:"holder"`
}

// Lifecycle describes the singleton definitions, checked annotation
// methods and disposal adapters seen when the application became ready.
type Lifecycle struct {
	Callbacks []Callback `json:"callbacks"`
	Problems  []string   `json:"problems"`
}

// Callback is a lifecycle registration, not proof of invocation. Spring
// stores annotation metadata by class, so Bean is empty for those rows.
type Callback struct {
	Bean   string `json:"bean"`
	Class  string `json:"class"`
	Phase  string `json:"phase"`
	Method string `json:"method"`
	Source string `json:"source"`
	// Every init needs paired observations of the exact singleton or proxy
	// target. Otherwise this records why the identity is uncertain.
	InitOrigin string `json:"init_origin,omitempty"`
	// Annotation is the unique active annotation on a checked method.
	Annotation string `json:"annotation,omitempty"`
}

// Bean is one registered bean definition.
type Bean struct {
	Type                 string `json:"type"`
	DefinitionClass      string `json:"definition_class"`
	FactoryBean          string `json:"factory_bean"`
	FactoryMethod        string `json:"factory_method"`
	ProductClassArgument bool   `json:"product_class_argument,omitempty"`
	Scope                string `json:"scope"`
	Role                 int    `json:"role"`
	Primary              bool   `json:"primary"`
	Lazy                 bool   `json:"lazy"`
	Resource             string `json:"resource"`
}

// SourceResult is the condition outcome for one class or bean method.
type SourceResult struct {
	Match    bool      `json:"match"`
	Outcomes []Outcome `json:"outcomes"`
}

// Outcome is one condition's result.
type Outcome struct {
	Condition string `json:"condition"`
	Match     bool   `json:"match"`
	Message   string `json:"message"`
}

// Mapping is one handler mapping.
type Mapping struct {
	Info   string   `json:"info"`
	Class  string   `json:"class"`
	Method string   `json:"method"`
	Params []string `json:"params"`
}

// BeanProps is one class as Spring's BeanWrapper sees it.
type BeanProps struct {
	NoArgConstructor bool           `json:"no_arg_constructor"`
	Properties       []BeanProperty `json:"properties"`
}

// BeanProperty is one PropertyDescriptor: its name, its type's binary
// name, and its read and write methods (nil when absent).
type BeanProperty struct {
	Name  string    `json:"name"`
	Type  string    `json:"type"`
	Read  *Accessor `json:"read"`
	Write *Accessor `json:"write"`
}

// Accessor is a property's method: its declaring class, name and
// parameter types (binary names).
type Accessor struct {
	Class  string   `json:"class"`
	Name   string   `json:"name"`
	Params []string `json:"params"`
}

// Chain is one security filter chain of the application's
// FilterChainProxy, in the proxy's order. Error is set, in place of a
// chain, when the witness could not read them.
type Chain struct {
	Matcher string   `json:"matcher"`
	Filters []string `json:"filters"`
	Error   string   `json:"error,omitempty"`
}

// Args are the inputs of Boot.
type Args struct {
	// Jar is the application's executable jar.
	Jar string
	// WorkDir holds the exploded jar and the compiled witness.
	WorkDir string
	// AppArgs and Env configure this boot: the reference configuration
	// under test.
	AppArgs []string
	Env     []string
	// Timeout bounds the boot. Zero means three minutes.
	Timeout time.Duration
	// Config is the reference configuration's name, recorded in the
	// facts.
	Config string
	// Describe adds JSON types (canonical names) to the ones the
	// handlers read and write.
	Describe []string
}

// Boot runs the application with the witness attached and returns the
// facts. The application is stopped as soon as it reports ready.
func Boot(ctx context.Context, args *Args) (*Facts, error) {
	java, err := jdk.Tool("java")
	if err != nil {
		return nil, err
	}
	javac, err := jdk.Tool("javac")
	if err != nil {
		return nil, err
	}
	exploded := filepath.Join(args.WorkDir, "exploded")
	startClass, err := explode(args.Jar, exploded)
	if err != nil {
		return nil, err
	}
	cp := []string{filepath.Join(exploded, "BOOT-INF", "classes"), filepath.Join(exploded, "BOOT-INF", "lib", "*")}
	wdir := filepath.Join(args.WorkDir, "witness")
	present, err := libraryClasses(filepath.Join(exploded, "BOOT-INF", "lib"))
	if err != nil {
		return nil, err
	}
	if err := build(javac, wdir, strings.Join(cp, string(os.PathListSeparator)), sourceSets(present)); err != nil {
		return nil, err
	}
	sum, err := fileSHA256(args.Jar)
	if err != nil {
		return nil, err
	}
	out := filepath.Join(args.WorkDir, "facts.json")
	os.Remove(out)
	timeout := args.Timeout
	if timeout == 0 {
		timeout = 3 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	argv := []string{
		"-Djago.witness.out=" + out, "-Djago.witness.exit=true",
		"-Djago.witness.describe=" + strings.Join(args.Describe, ","),
		"-cp", strings.Join(append(cp, wdir), string(os.PathListSeparator)),
		startClass,
	}
	cmd := child.CommandContext(ctx, java, append(argv, args.AppArgs...)...)
	cmd.Env = append(os.Environ(), args.Env...)
	cmd.Dir = args.WorkDir
	log, err := os.Create(filepath.Join(args.WorkDir, "boot.log"))
	if err != nil {
		return nil, err
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	runErr := cmd.Run()
	data, err := os.ReadFile(out)
	if err != nil {
		tail, _ := os.ReadFile(log.Name())
		if len(tail) > 4000 {
			tail = tail[len(tail)-4000:]
		}
		return nil, fmt.Errorf("witness: the application did not report (%v); end of its log:\n%s", runErr, tail)
	}
	f := &Facts{}
	if err := json.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("witness: %w", err)
	}
	sort.Strings(f.Exclusions)
	f.JarSHA256, f.Config, f.Args = sum, args.Config, args.AppArgs
	return f, nil
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:]), nil
}

// JarSHA256 is the digest a facts file records for a jar.
func JarSHA256(path string) (string, error) { return fileSHA256(path) }

// libraryClasses lists the class files of the application's
// dependency jars, for choosing which witness sources compile.
func libraryClasses(lib string) (map[string]bool, error) {
	jars, err := filepath.Glob(filepath.Join(lib, "*.jar"))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, j := range jars {
		zr, err := zip.OpenReader(j)
		if err != nil {
			return nil, fmt.Errorf("witness: %s: %w", j, err)
		}
		for _, f := range zr.File {
			if strings.HasSuffix(f.Name, ".class") {
				out[f.Name] = true
			}
		}
		zr.Close()
	}
	return out, nil
}

// sourceSets chooses the witness sources the class path can compile.
func sourceSets(present map[string]bool) []string {
	sets := []string{"java"}
	if present["org/springframework/web/servlet/mvc/method/annotation/RequestMappingHandlerMapping.class"] {
		sets = append(sets, "mvc")
		if present["tools/jackson/databind/ObjectMapper.class"] {
			sets = append(sets, "jackson3")
		}
		if present["com/fasterxml/jackson/databind/ObjectMapper.class"] {
			sets = append(sets, "jackson2")
		}
		// The validation half only beside a Validator: without one the
		// routes are still dumped (MvcDump reaches it by name).
		if present["jakarta/validation/Validator.class"] {
			sets = append(sets, "validation")
		}
	}
	return sets
}

// explode unpacks a Boot jar and returns its Start-Class.
// Explode unpacks a Spring Boot jar into dir and returns its start
// class, for running the application from BOOT-INF/classes and
// BOOT-INF/lib with other classes beside it (the witness; the hybrid
// cut, internal/cut).
func Explode(jar, dir string) (string, error) { return explode(jar, dir) }

func explode(jar, dir string) (string, error) {
	zr, err := zip.OpenReader(jar)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	start := ""
	for _, f := range zr.File {
		dst := filepath.Join(dir, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(dst, filepath.Clean(dir)+string(os.PathSeparator)) {
			return "", fmt.Errorf("witness: jar entry escapes the work directory: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return "", err
		}
		if f.Name == "META-INF/MANIFEST.MF" {
			for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n ", ""), "\n") {
				if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Start-Class:"); ok {
					start = strings.TrimSpace(v)
				}
			}
		}
	}
	if start == "" {
		return "", fmt.Errorf("witness: %s has no Start-Class: not a Spring Boot executable jar", jar)
	}
	return start, nil
}

func build(javac, dir, classpath string, sets []string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	var paths []string
	for _, set := range sets {
		err := fs.WalkDir(source, set, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := source.ReadFile(p)
			if err != nil {
				return err
			}
			dst := filepath.Join(dir, "src", set, strings.TrimPrefix(p, set+"/"))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			paths = append(paths, dst)
			return os.WriteFile(dst, data, 0o644)
		})
		if err != nil {
			return err
		}
	}
	out, err := child.Command(javac, append([]string{"-nowarn", "--release", "17", "-cp", classpath, "-d", dir}, paths...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("witness: compiling the witness: %w\n%s", err, out)
	}
	meta := filepath.Join(dir, "META-INF")
	if err := os.MkdirAll(meta, 0o755); err != nil {
		return err
	}
	const factories = "org.springframework.context.ApplicationListener=jago.witness.Witness\n" +
		"org.springframework.context.ApplicationContextInitializer=jago.witness.Witness$ObserveInit\n"
	return os.WriteFile(filepath.Join(meta, "spring.factories"), []byte(factories), 0o644)
}
