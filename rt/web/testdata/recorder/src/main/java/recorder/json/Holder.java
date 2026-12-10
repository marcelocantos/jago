// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import java.util.ArrayList;
import java.util.List;

/** Initialisers of beans held by a bean: the nested bean is constructed too. */
public class Holder {
    private Init inner = new Init();
    private List<Init> items = new ArrayList<>();
    private Computed computed;

    public Init getInner() { return inner; }
    public void setInner(Init inner) { this.inner = inner; }
    public List<Init> getItems() { return items; }
    public void setItems(List<Init> items) { this.items = items; }
    public Computed getComputed() { return computed; }
    public void setComputed(Computed computed) { this.computed = computed; }
}
