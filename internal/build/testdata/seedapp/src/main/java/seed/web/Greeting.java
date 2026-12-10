// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package seed.web;

/** The JSON body of a greeting. */
public class Greeting {
    private final String text;
    private final int length;

    public Greeting(String text) {
        this.text = text;
        this.length = text.length();
    }

    public String getText() {
        return text;
    }

    public int getLength() {
        return length;
    }
}
