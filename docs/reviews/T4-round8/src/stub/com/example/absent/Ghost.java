// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package com.example.absent;

/** Compile-only. Not shipped in the jar. */
public class Ghost {
    public static Object enter(String name) throws ClassNotFoundException {
        return Class.forName(name);
    }
}
