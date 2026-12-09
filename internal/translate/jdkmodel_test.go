// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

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

func TestJDKModelNamesRealMembers(t *testing.T) {
	javac, err := jdk.Tool("javac")
	if err != nil {
		t.Skipf("needs a JDK: %v", err)
	}
	java, _ := jdk.Tool("java")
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
	dir := t.TempDir()
	src := filepath.Join(dir, "ModelCheck.java")
	if err := os.WriteFile(src, []byte(modelChecker), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(javac, "-nowarn", "-d", dir, src).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	cmd := exec.Command(java, "-cp", dir, "ModelCheck")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("checker: %v\n%s", err, stderr.String())
	}
	if stdout.Len() > 0 {
		t.Errorf("model entries that do not name real JDK members:\n%s", stdout.String())
	}
	t.Logf("%d JDK model entries checked against the JDK", len(lines))
}
