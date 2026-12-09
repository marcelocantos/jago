// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package fakepack;

/** A framework class an application class extends (template method). */
public abstract class Template {
    private final String prefix;

    protected Template(String prefix) {
        this.prefix = prefix;
    }

    public final String run(String input) {
        return prefix + "[" + transform(input) + "]" + suffix();
    }

    protected abstract String transform(String input);

    protected String suffix() {
        return ".";
    }

    public String prefix() {
        return prefix;
    }
}
