// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

/**
 * A record whose compact constructor normalises and validates. Jackson
 * reads a record through its canonical constructor, so the logic runs
 * for every input, including {}.
 */
public record Tag(String name, int weight, String note) {
    public Tag {
        if (name == null) {
            name = "untagged";
        }
        if (weight < 0) {
            throw new IllegalArgumentException("weight must not be negative: " + weight);
        }
        if (note == null) {
            note = name + "!";
        }
    }
}
