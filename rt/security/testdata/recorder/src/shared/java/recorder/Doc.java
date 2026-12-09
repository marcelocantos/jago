// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder;

/** A value with an owner, for expressions that read a property of an argument. */
public class Doc {
    private final String owner;
    private final int size;

    public Doc(String owner, int size) {
        this.owner = owner;
        this.size = size;
    }

    public String getOwner() {
        return owner;
    }

    public int getSize() {
        return size;
    }
}
