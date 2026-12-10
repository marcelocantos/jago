// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rec;

import java.lang.reflect.Type;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import recorder.json.Cyc;
import recorder.json.Node;

/**
 * Object graphs that cannot be read from JSON because they refer to
 * themselves, or are deeper than the nesting limit: the driver asks for
 * one by name and records how Jackson fails to write it (the exception
 * class, its message and the reference chain).
 */
final class Graphs {
    private Graphs() {}

    static final Type MAP = new org.springframework.core.ParameterizedTypeReference<Map<String, Object>>() {}.getType();
    static final Type LIST = new org.springframework.core.ParameterizedTypeReference<List<Object>>() {}.getType();

    static Type type(String name) {
        switch (name) {
            case "map-cycle":
            case "map-holds-cycle":
                return MAP;
            case "list-cycle":
                return LIST;
            case "node-self-in-list":
            case "node-self-in-list-deep":
                return Node.class;
            default:
                return Cyc.class;
        }
    }

    static Object build(String name) {
        switch (name) {
            case "self": {
                Cyc a = cyc("a");
                a.setSelf(a);
                return a;
            }
            case "self-below": {
                // A direct self-reference one property down: the chain names both levels.
                Cyc root = cyc("root");
                Cyc a = cyc("a");
                a.setSelf(a);
                root.setNext(a);
                return root;
            }
            case "self-below-2": {
                Cyc root = cyc("root");
                Cyc mid = cyc("mid");
                Cyc a = cyc("a");
                a.setSelf(a);
                mid.setNext(a);
                root.setNext(mid);
                return root;
            }
            case "two-cycle": {
                Cyc a = cyc("a");
                Cyc b = cyc("b");
                a.setNext(b);
                b.setNext(a);
                return a;
            }
            case "three-cycle": {
                Cyc a = cyc("a");
                Cyc b = cyc("b");
                Cyc c = cyc("c");
                a.setNext(b);
                b.setNext(c);
                c.setNext(a);
                return a;
            }
            case "map-cycle": {
                Map<String, Object> m = new LinkedHashMap<>();
                m.put("k", 1);
                m.put("self", m);
                return m;
            }
            case "map-holds-cycle": {
                Map<String, Object> m = new LinkedHashMap<>();
                Cyc a = cyc("a");
                a.setSelf(a);
                m.put("first", 1);
                m.put("bean", a);
                return m;
            }
            case "list-cycle": {
                List<Object> l = new ArrayList<>();
                l.add("x");
                l.add(l);
                return l;
            }
            case "node-self-in-list": {
                Node n = new Node();
                n.setName("n");
                List<Node> children = new ArrayList<>();
                children.add(n);
                n.setChildren(children);
                return n;
            }
            case "node-self-in-list-deep": {
                Node root = new Node();
                root.setName("root");
                Node n = new Node();
                n.setName("n");
                List<Node> children = new ArrayList<>();
                children.add(n);
                n.setChildren(children);
                List<Node> top = new ArrayList<>();
                top.add(new Node());
                top.add(n);
                root.setChildren(top);
                return root;
            }
            case "chain-999":
                return chain(999);
            case "chain-1000":
                return chain(1000);
            case "chain-1001":
                return chain(1001);
            case "chain-1200":
                return chain(1200);
            default:
                throw new IllegalArgumentException("no graph " + name);
        }
    }

    private static Cyc cyc(String name) {
        Cyc c = new Cyc();
        c.setName(name);
        return c;
    }

    /** n Cyc beans linked through next. */
    private static Cyc chain(int n) {
        Cyc head = null;
        for (int i = 0; i < n; i++) {
            Cyc c = cyc("n" + i);
            c.setNext(head);
            head = c;
        }
        return head;
    }
}
