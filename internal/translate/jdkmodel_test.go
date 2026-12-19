// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
	"github.com/marcelocantos/jago/internal/jdk"
	"github.com/marcelocantos/jago/packs"
)

// modelChecker verifies, by reflection on the JDK itself, that each
// model entry names a class that exists and a member that class has
// (declared or inherited): a mistyped descriptor would otherwise only
// ever show as an "unmodelled member" diagnostic.
const modelChecker = `
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.lang.invoke.MethodType;
import java.lang.reflect.Constructor;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.ArrayDeque;
import java.util.Deque;
import java.util.HashSet;
import java.util.Set;

public class ModelCheck {
    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in));
        String line;
        while ((line = in.readLine()) != null) {
            String[] parts = line.split("\t", -1);
            String cls = parts[0].replace('/', '.');
            Class<?> c;
            try {
                c = Class.forName(cls, false, ModelCheck.class.getClassLoader());
            } catch (Throwable t) {
                System.out.println(parts[0] + ": no such class");
                continue;
            }
            if (parts.length < 2 || parts[1].isEmpty()) {
                continue;
            }
            String key = parts[1];
            if (!has(c, key)) {
                System.out.println(parts[0] + ": no member " + key);
            }
        }
    }

    static boolean has(Class<?> c, String key) {
        int paren = key.indexOf('(');
        String name = paren < 0 ? key : key.substring(0, paren);
        String desc = paren < 0 ? null : key.substring(paren);
        if (name.equals("<init>")) {
            for (Constructor<?> k : c.getDeclaredConstructors()) {
                if (MethodType.methodType(void.class, k.getParameterTypes()).toMethodDescriptorString().equals(desc)) {
                    return true;
                }
            }
            return false;
        }
        Set<Class<?>> seen = new HashSet<>();
        Deque<Class<?>> todo = new ArrayDeque<>();
        todo.add(c);
        if (c.isInterface()) {
            todo.add(Object.class);
        }
        while (!todo.isEmpty()) {
            Class<?> k = todo.poll();
            if (k == null || !seen.add(k)) {
                continue;
            }
            for (Method m : k.getDeclaredMethods()) {
                if (!m.getName().equals(name)) {
                    continue;
                }
                if (desc == null || MethodType.methodType(m.getReturnType(), m.getParameterTypes()).toMethodDescriptorString().equals(desc)) {
                    return true;
                }
            }
            if (desc == null) {
                for (Field f : k.getDeclaredFields()) {
                    if (f.getName().equals(name)) {
                        return true;
                    }
                }
            }
            if (k.getSuperclass() != null) {
                todo.add(k.getSuperclass());
            }
            for (Class<?> i : k.getInterfaces()) {
                todo.add(i);
            }
        }
        return false;
    }
}
`

// java25Types are the model entries whose classes exist only in
// JDK 22 or later (Java 22 to 25 API): checked on $JAGO_JAVA25_HOME
// when it is set, and otherwise reported as not checked.
var java25Types = map[string]bool{
	"java/lang/ScopedValue":            true,
	"java/lang/ScopedValue$Carrier":    true,
	"java/lang/ScopedValue$CallableOp": true,
	"java/util/stream/Gatherer":        true,
	"java/util/stream/Gatherers":       true,
}

// java25Members are Java 22 to 25 members of classes the base JDK has.
var java25Members = map[string]bool{
	"java/util/stream/Stream\tgather(Ljava/util/stream/Gatherer;)Ljava/util/stream/Stream;": true,
}

// runModelChecker asks a JDK about each "class\tmember" line and returns
// the lines of the answer that name a missing class or member.
func runModelChecker(t *testing.T, home string, lines []string) []string {
	t.Helper()
	javac, java := filepath.Join(home, "bin", "javac"), filepath.Join(home, "bin", "java")
	dir := t.TempDir()
	src := filepath.Join(dir, "ModelCheck.java")
	if err := os.WriteFile(src, []byte(modelChecker), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := child.Command(javac, "-nowarn", "-d", dir, src).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	cmd := child.Command(java, "-cp", dir, "ModelCheck")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("checker: %v\n%s", err, stderr.String())
	}
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// inputOf maps a checker complaint back to the line that caused it.
func inputOf(complaint string) string {
	i := strings.Index(complaint, ": ")
	cls, rest := complaint[:i], complaint[i+2:]
	if rest == "no such class" {
		return cls + "\t"
	}
	return cls + "\t" + strings.TrimPrefix(rest, "no member ")
}

func TestJDKModelNamesRealMembers(t *testing.T) {
	home, err := jdk.Home()
	if err != nil {
		t.Skipf("needs a JDK: %v", err)
	}
	m, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for name, mt := range m.Types {
		if !strings.HasPrefix(m.Pack[name], "jdk-") {
			continue
		}
		lines = append(lines, name+"\t")
		for key := range mt.Members {
			// "lambda:<member>" names the functional method a lambda
			// for the type implements.
			lines = append(lines, name+"\t"+strings.TrimPrefix(key, "lambda:"))
		}
		for _, s := range mt.Supers {
			lines = append(lines, s+"\t")
			if _, ok := m.Types[s]; !ok {
				t.Errorf("%s: super %s is not modelled", name, s)
			}
		}
	}
	sort.Strings(lines)
	missing := runModelChecker(t, home, lines)
	// What the base JDK lacks: Java 22 to 25 API, checked on JDK 25.
	var later, wrong []string
	for _, c := range missing {
		if java25Types[strings.SplitN(c, ": ", 2)[0]] || java25Members[inputOf(c)] {
			later = append(later, inputOf(c))
		} else {
			wrong = append(wrong, c)
		}
	}
	if len(later) > 0 {
		if home25, ok := jdkFor(25); ok && home25 != "" {
			for _, c := range runModelChecker(t, home25, later) {
				wrong = append(wrong, c+" (on JDK 25)")
			}
		} else {
			t.Logf("%d model entries for Java 22 to 25 API were not checked: %s", len(later), skipNeedsJDK(25))
		}
	}
	if len(wrong) > 0 {
		t.Errorf("model entries that do not name real JDK members:\n%s", strings.Join(wrong, "\n"))
	}
	t.Logf("%d JDK model entries checked against the JDK", len(lines))
}
