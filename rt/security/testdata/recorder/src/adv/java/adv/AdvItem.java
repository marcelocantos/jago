// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
//
// From the independent review of rt/security (docs/reviews/rt-security/java),
// recorded here by this recorder on every Boot line.

package adv;

public class AdvItem {
    public static class Meta {
        private final String owner;
        public Meta(String owner) { this.owner = owner; }
        public String getOwner() { return owner; }
    }

    private final Meta meta;
    private final String owner;
    private final int level;

    public AdvItem(String owner, int level) {
        this.meta = new Meta(owner);
        this.owner = owner;
        this.level = level;
    }

    public Meta getMeta() { return meta; }
    public String getOwner() { return owner; }
    public int getLevel() { return level; }
}
