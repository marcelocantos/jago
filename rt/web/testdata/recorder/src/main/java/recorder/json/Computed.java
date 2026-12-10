// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.json;

import java.util.ArrayList;
import java.util.List;

/**
 * A bean whose constructor and setter compute other fields. The log
 * shows which of them ran, in order.
 */
public class Computed {
    private String name;
    private String slug;
    private int size;
    private final String kind;
    private final List<String> log = new ArrayList<>();

    public Computed() {
        this.kind = "computed";
        this.slug = "new";
        log.add("ctor");
    }

    public String getName() { return name; }
    public void setName(String name) {
        this.name = name;
        this.slug = name == null ? "none" : name.toLowerCase().replace(' ', '-');
        log.add("setName");
    }
    public String getSlug() { return slug; }
    public int getSize() { return size; }
    public void setSize(int size) { this.size = size * 2; log.add("setSize"); }
    public String getKind() { return kind; }
    public List<String> getLog() { return log; }
}
