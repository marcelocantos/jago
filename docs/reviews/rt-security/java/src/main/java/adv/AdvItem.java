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
