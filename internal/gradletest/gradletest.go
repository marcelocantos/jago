// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package gradletest runs the Gradle builds of the test fixtures (the
// seeded application, the probes, the Kafka and Temporal fixtures)
// against one shared, persistent Gradle user home, so that concurrent
// gates resolve dependencies once rather than each downloading them
// into a fresh home.
//
// Every build first runs --offline. Only when the offline build fails
// because the cache lacks something does it go online, and then under
// an exclusive file lock in the shared home, so that concurrent gates
// on a cold cache fetch one at a time; a gate that waited on the lock
// tries offline again first, because the holder has usually just
// fetched what it needs.
package gradletest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/marcelocantos/jago/internal/child"
)

// Home is the shared Gradle user home: $JAGO_GRADLE_HOME, else
// $XDG_CACHE_HOME/jago-gradle, else ~/.cache/jago-gradle.
func Home() (string, error) {
	if h := os.Getenv("JAGO_GRADLE_HOME"); h != "" {
		return h, nil
	}
	if c := os.Getenv("XDG_CACHE_HOME"); c != "" {
		return filepath.Join(c, "jago-gradle"), nil
	}
	u, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(u, ".cache", "jago-gradle"), nil
}

// Result says how a build ran.
type Result struct {
	Output []byte
	// Online is true when the offline build missed the cache and the
	// build was run online.
	Online bool
}

// Run runs `gradle --no-daemon <args>` with JAVA_HOME set to javaHome
// (when not empty) and the shared user home. args must not name a
// user home (-g) or --offline; Run adds both.
func Run(javaHome string, args ...string) (Result, error) {
	home, err := Home()
	if err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		return Result{}, err
	}
	out, err := gradle(javaHome, home, true, args)
	if err == nil {
		return Result{Output: out}, nil
	}
	if errors.Is(err, context.DeadlineExceeded) || !CacheMiss(out) {
		return Result{Output: out}, fmt.Errorf("gradle (offline): %v\n%s", err, out)
	}
	unlock, lerr := lock(filepath.Join(home, "jago-online.lock"))
	if lerr != nil {
		return Result{Output: out}, lerr
	}
	defer unlock()
	if out, err := gradle(javaHome, home, true, args); err == nil {
		return Result{Output: out}, nil
	} else if errors.Is(err, context.DeadlineExceeded) || !CacheMiss(out) {
		return Result{Output: out}, fmt.Errorf("gradle (offline): %v\n%s", err, out)
	}
	out, err = gradle(javaHome, home, false, args)
	if err != nil {
		return Result{Output: out, Online: true}, fmt.Errorf("gradle (online, after an offline cache miss): %v\n%s", err, out)
	}
	return Result{Output: out, Online: true}, nil
}

// One Gradle invocation normally takes seconds. Leave room for cold
// downloads, but fail a stuck invocation within the shortest package
// timeout (ten minutes), even when a descendant holds the output pipe.
const gradleTimeout = 5 * time.Minute

func gradle(javaHome, home string, offline bool, args []string) ([]byte, error) {
	a := []string{"--no-daemon", "-g", home}
	if offline {
		a = append(a, "--offline")
	}
	ctx, cancel := context.WithTimeout(context.Background(), gradleTimeout)
	defer cancel()
	cmd := child.CommandContext(ctx, "gradle", append(a, args...)...)
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = os.Environ()
	if javaHome != "" {
		cmd.Env = append(cmd.Env, "JAVA_HOME="+javaHome)
	}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return out, fmt.Errorf("after %v: %w", gradleTimeout, ctx.Err())
	}
	return out, err
}

// CacheMiss reports whether an --offline build's output says it failed
// for want of something in the dependency or plugin cache.
func CacheMiss(out []byte) bool {
	for _, s := range []string{
		"available for offline mode",
		"No cached version",
		"offline mode",
		"could not resolve plugin artifact",
	} {
		if bytes.Contains(out, []byte(s)) {
			return true
		}
	}
	return false
}

func lock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, fmt.Errorf("lock %s: %v", path, err)
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}
