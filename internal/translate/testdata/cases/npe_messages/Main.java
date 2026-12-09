package cases.npe_messages;

import java.util.HashMap;
import java.util.List;
import java.util.Map;

public class Main {
    static class Node {
        String name;
        Node next;
        int[] data;
        Node[] kids;
        Integer count;

        Node(String name) {
            this.name = name;
        }

        Node getNext() {
            return next;
        }

        String getName() {
            return name;
        }
    }

    static Node root;
    static String label;
    Node field;

    interface Run {
        void run();
    }

    static void expect(Run r) {
        try {
            r.run();
            System.out.println("no exception");
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
    }

    static Node make() {
        return null;
    }

    void instance() {
        expect(() -> field.getName());
        expect(() -> System.out.println(this.field.name));
    }

    public static void main(String[] args) {
        Node local = null;
        Node chain = new Node("a");
        String s = null;
        int[] arr = null;
        Node[] nodes = new Node[2];
        Map<String, Integer> map = new HashMap<>();
        List<String> list = null;
        expect(() -> local.getName());
        expect(() -> System.out.println(local.name));
        expect(() -> local.name = "x");
        expect(() -> chain.next.getName());
        expect(() -> chain.getNext().getName());
        expect(() -> chain.getNext().name.length());
        expect(() -> chain.next.next.name.trim());
        expect(() -> s.length());
        expect(() -> s.equals("x"));
        expect(() -> System.out.println(arr[0]));
        expect(() -> arr[0] = 1);
        expect(() -> System.out.println(arr.length));
        expect(() -> nodes[1].getName());
        expect(() -> nodes[0].name.length());
        expect(() -> chain.data[0]++);
        expect(() -> chain.kids[1].getName());
        expect(() -> root.getName());
        expect(() -> label.isEmpty());
        expect(() -> make().getName());
        expect(() -> Main.make().next.getName());
        expect(() -> list.size());
        expect(() -> {
            for (String x : list) {
                System.out.println(x);
            }
        });
        expect(() -> {
            int v = map.get("missing");
            System.out.println(v);
        });
        expect(() -> {
            int v = chain.count;
            System.out.println(v);
        });
        expect(() -> {
            long v = chain.count + 1L;
            System.out.println(v);
        });
        expect(() -> {
            throw null;
        });
        expect(() -> ((Node) null).getName());
        expect(() -> (local != null ? local : null).getName());
        expect(() -> chain.name.concat(s));
        expect(() -> new Main().instance());
        new Main().instance();
        expect(() -> {
            String t = s;
            t.toUpperCase();
        });
        expect(() -> {
            Object o = null;
            o.hashCode();
        });
        expect(() -> {
            Boolean b = null;
            if (b) {
                System.out.println("true");
            }
        });
        expect(() -> {
            Node n = nodes[0];
            n.next.name = "y";
        });
        expect(() -> chain.getName().length());
        chain.name = null;
        expect(() -> chain.getName().length());
        expect(() -> chain.name.length());
        expect(() -> java.util.Objects.requireNonNull(s));
        expect(() -> java.util.Objects.requireNonNull(s, "s must not be null"));
        expect(() -> "abc".contains(s));
        expect(() -> Integer.parseInt(s.trim()));
    }
}
