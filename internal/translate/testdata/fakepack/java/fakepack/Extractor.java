// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package fakepack;

import java.util.ArrayList;
import java.util.List;

/**
 * An abstract framework class the application extends: the framework
 * implements the callback interface and calls back into the
 * subclass's methods.
 */
public abstract class Extractor<T> implements Visitor<List<T>> {
    protected abstract T mapKey(String key);

    protected boolean keep(T value) {
        return true;
    }

    @Override
    public final List<T> visit(String key, int n) {
        List<T> out = new ArrayList<>();
        for (int i = 0; i < n; i++) {
            T v = mapKey(key + i);
            if (keep(v)) {
                out.add(v);
            }
        }
        return out;
    }
}
