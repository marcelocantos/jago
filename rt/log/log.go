// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package log stands in for slf4j over logback as Spring Boot sets it
// up: loggers by name, levels from logging.level.*, slf4j's {} message
// formatting, and Boot's default console pattern. It is a stand-in
// until the logging accommodation of target T14: the oracle does not
// compare logs, and nothing beyond what README.md lists is reproduced.
package log

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/marcelocantos/jago/rt/java"
)

// Level is a logback level.
type Level int

// The levels, least severe first.
const (
	Trace Level = iota
	Debug
	Info
	Warn
	Error
	Off
)

var levelNames = [...]string{"TRACE", "DEBUG", "INFO", "WARN", "ERROR", "OFF"}

func (l Level) String() string { return levelNames[l] }

// ParseLevel reads a logging.level value as Boot does (case-insensitive;
// FATAL is ERROR).
func ParseLevel(s string) (Level, error) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "TRACE", "ALL":
		return Trace, nil
	case "DEBUG":
		return Debug, nil
	case "INFO":
		return Info, nil
	case "WARN":
		return Warn, nil
	case "ERROR", "FATAL":
		return Error, nil
	case "OFF":
		return Off, nil
	}
	return Info, fmt.Errorf("log: logging.level value %q is not a level", s)
}

// Config is what Boot's logging system reads from the environment.
type Config struct {
	// Levels are logging.level.<name> by logger name; "root" for the
	// root logger.
	Levels map[string]string
	// Application is spring.application.name, printed in brackets.
	Application string
	// Out receives the lines; standard output when nil.
	Out io.Writer
	// Now is the clock; time.Now when nil.
	Now func() time.Time
}

type state struct {
	mu      sync.Mutex
	levels  map[string]Level
	root    Level
	app     string
	out     io.Writer
	now     func() time.Time
	loggers map[string]*Logger
}

var global = &state{root: Info, levels: map[string]Level{}, out: os.Stdout, now: time.Now, loggers: map[string]*Logger{}}

// Configure applies the logging configuration. A level that is not
// one is an error, as Boot's LoggingApplicationListener refuses it.
func Configure(cfg *Config) error {
	global.mu.Lock()
	defer global.mu.Unlock()
	global.levels = map[string]Level{}
	global.root = Info
	for name, v := range cfg.Levels {
		l, err := ParseLevel(v)
		if err != nil {
			return err
		}
		if strings.EqualFold(name, "root") {
			global.root = l
			continue
		}
		global.levels[name] = l
	}
	global.app = cfg.Application
	global.out = cfg.Out
	if global.out == nil {
		global.out = os.Stdout
	}
	global.now = cfg.Now
	if global.now == nil {
		global.now = time.Now
	}
	return nil
}

// Logger is org.slf4j.Logger.
type Logger struct {
	name string
	// skip, when set, turns the logger off while it reports true: a
	// Temporal workflow's replay-aware logger (rt/temporal).
	skip func() bool
}

// ReplayAware is the logger of l's name that logs nothing while skip
// reports true, as the Temporal Java SDK's ReplayAwareLogger, which
// Workflow.getLogger returns, logs nothing while the workflow replays.
// skip is asked at each call, of the calling thread.
func (l *Logger) ReplayAware(skip func() bool) *Logger { return &Logger{name: l.name, skip: skip} }

// GetLogger is LoggerFactory.getLogger(String).
func GetLogger(name string) *Logger {
	global.mu.Lock()
	defer global.mu.Unlock()
	if l := global.loggers[name]; l != nil {
		return l
	}
	l := &Logger{name: name}
	global.loggers[name] = l
	return l
}

// GetLoggerClass is LoggerFactory.getLogger(Class): the class's name.
func GetLoggerClass(c *java.Class) *Logger {
	if c == nil {
		panic(java.NewNullPointerException(java.NullString))
	}
	return GetLogger(c.GetName())
}

// GetName is Logger.getName().
func (l *Logger) GetName() string { return l.name }

// effective is logback's effective level: the nearest configured
// ancestor by dotted name, else the root's.
func (l *Logger) effective() Level {
	global.mu.Lock()
	defer global.mu.Unlock()
	name := l.name
	for {
		if v, ok := global.levels[name]; ok {
			return v
		}
		i := strings.LastIndexByte(name, '.')
		if i < 0 {
			return global.root
		}
		name = name[:i]
	}
}

// IsEnabled is isTraceEnabled() and the rest. The level is a process
// default (configuration, and on a Temporal workflow whether it is
// replaying), so the answer is one too.
func (l *Logger) IsEnabled(level Level) bool {
	java.ProcessDefault("the log level")
	return l.enabled(level)
}

// enabled is IsEnabled for writing a line: what is logged is not a
// value the program reads.
func (l *Logger) enabled(level Level) bool {
	if l.skip != nil && l.skip() {
		return false
	}
	return level >= l.effective() && level != Off
}

// Log is one slf4j call: the message pattern and its arguments (a
// Throwable among them as slf4j treats it).
func (l *Logger) Log(level Level, pattern string, args []any) {
	if !l.enabled(level) {
		return
	}
	msg, thrown := Format(pattern, args)
	global.mu.Lock()
	defer global.mu.Unlock()
	var sb strings.Builder
	now := global.now()
	sb.WriteString(now.Format("2006-01-02T15:04:05.000Z07:00"))
	fmt.Fprintf(&sb, " %5s %d --- ", level, os.Getpid())
	if global.app != "" {
		sb.WriteString("[" + global.app + "] ")
	}
	thread := "main"
	if th := java.CurrentThread(); th != nil {
		thread = th.GetName()
	}
	fmt.Fprintf(&sb, "[%15.15s] %-40.40s : %s\n", tail(thread, 15), Abbreviate(l.name, 39), msg)
	if thrown != nil {
		writeThrowable(&sb, thrown, "")
	}
	io.WriteString(global.out, sb.String())
}

func tail(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

func writeThrowable(sb *strings.Builder, t java.Throwable, prefix string) {
	sb.WriteString(prefix + t.ToString() + "\n")
	if c := t.GetCause(); c != nil && c != t {
		writeThrowable(sb, c, "Caused by: ")
	}
}

// Abbreviate is logback's TargetLengthBasedClassNameAbbreviator: package
// segments shortened to their first letter, from the left, until the
// name fits.
func Abbreviate(name string, target int) string {
	if len(name) <= target {
		return name
	}
	parts := strings.Split(name, ".")
	length := len(name)
	for i := 0; i < len(parts)-1 && length > target; i++ {
		if len(parts[i]) > 1 {
			length -= len(parts[i]) - 1
			parts[i] = parts[i][:1]
		}
	}
	return strings.Join(parts, ".")
}

// Format is slf4j's MessageFormatter.arrayFormat: each {} takes the next
// argument (String.valueOf, arrays deeply), \{} is a literal {}, \\{}
// a backslash and an anchor. A Throwable left over after the anchors
// are filled is returned as the exception.
func Format(pattern string, args []any) (string, java.Throwable) {
	var thrown java.Throwable
	if n := len(args); n > 0 {
		if t, ok := args[n-1].(java.Throwable); ok && countAnchors(pattern) < n {
			thrown = t
			args = args[:n-1]
		}
	}
	if pattern == java.NullString {
		return "null", thrown
	}
	var sb strings.Builder
	i, used := 0, 0
	for used < len(args) {
		j := strings.Index(pattern[i:], "{}")
		if j < 0 {
			break
		}
		j += i
		switch {
		case j >= 1 && pattern[j-1] == '\\' && !(j >= 2 && pattern[j-2] == '\\'):
			// \{} : a literal {}.
			sb.WriteString(pattern[i : j-1])
			sb.WriteString("{")
			i = j + 1
		case j >= 2 && pattern[j-1] == '\\' && pattern[j-2] == '\\':
			// \\{} : a backslash, then the anchor.
			sb.WriteString(pattern[i : j-1])
			sb.WriteString(valueOf(args[used]))
			used++
			i = j + 2
		default:
			sb.WriteString(pattern[i:j])
			sb.WriteString(valueOf(args[used]))
			used++
			i = j + 2
		}
	}
	sb.WriteString(pattern[i:])
	return sb.String(), thrown
}

func countAnchors(pattern string) int { return strings.Count(pattern, "{}") }

// valueOf is slf4j's safeObjectAppend: String.valueOf, arrays as
// Arrays.toString, and a failing toString reported in place.
func valueOf(v any) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = "[FAILED toString()]"
		}
	}()
	switch a := v.(type) {
	case []any:
		parts := make([]string, len(a))
		for i, e := range a {
			parts[i] = valueOf(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return java.Str(v)
}

// Levels lists the configured logger levels, for tests and reports.
func Levels() map[string]string {
	global.mu.Lock()
	defer global.mu.Unlock()
	out := map[string]string{"root": global.root.String()}
	names := make([]string, 0, len(global.levels))
	for n := range global.levels {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		out[n] = global.levels[n].String()
	}
	return out
}
