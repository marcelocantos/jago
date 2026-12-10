package cases.r2_eq_app_positions;

/** Allowed ==: application types in fields, array slots, returns, and null. */
public class Main {
    static class Node {
        final int v;
        Node next;
        Node(int v) { this.v = v; }
    }
    static Node head;
    static Node make(int v) { return new Node(v); }
    static boolean same(Node a, Node b) { return a == b; }

    public static void main(String[] args) {
        Node a = new Node(1);
        Node b = new Node(1);
        head = a;
        System.out.println(same(a, b) + " " + same(a, a) + " " + same(head, a) + " " + (head != b));
        Node[] arr = {a, b, a};
        System.out.println((arr[0] == arr[2]) + " " + (arr[0] == arr[1]) + " " + (arr[1] != a));
        System.out.println((make(1) == make(1)) + " " + (make(1) != a));
        Node n = null;
        System.out.println((n == null) + " " + (a != null) + " " + (n != a));
        Node look = a;
        System.out.println((look == a) + " " + (look == b));
    }
}
