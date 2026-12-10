package review.json;

public class Node {
    private String name;
    private Node self;
    public String getName() { return name; }
    public void setName(String name) { this.name = name; }
    public Node getSelf() { return self; }
    public void setSelf(Node self) { this.self = self; }
}
