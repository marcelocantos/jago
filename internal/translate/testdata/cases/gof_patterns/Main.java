package cases.gof_patterns;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Consumer;

public class Main {
    // Builder.
    static final class Request {
        final String method, url;
        final Map<String, String> headers;
        final int timeout;

        private Request(Builder b) {
            this.method = b.method;
            this.url = b.url;
            this.headers = new LinkedHashMap<>(b.headers);
            this.timeout = b.timeout;
        }

        static Builder to(String url) {
            return new Builder(url);
        }

        static final class Builder {
            private final String url;
            private String method = "GET";
            private final Map<String, String> headers = new LinkedHashMap<>();
            private int timeout = 30;

            private Builder(String url) {
                this.url = url;
            }

            Builder method(String m) {
                this.method = m;
                return this;
            }

            Builder header(String k, String v) {
                headers.put(k, v);
                return this;
            }

            Builder timeout(int seconds) {
                if (seconds <= 0) {
                    throw new IllegalArgumentException("timeout must be positive");
                }
                this.timeout = seconds;
                return this;
            }

            Request build() {
                return new Request(this);
            }
        }

        @Override
        public String toString() {
            return method + " " + url + " " + headers + " " + timeout + "s";
        }
    }

    // Visitor.
    interface Node {
        <R> R accept(Visitor<R> v);
    }

    interface Visitor<R> {
        R leaf(int value);

        R branch(Node left, Node right);
    }

    static class Leaf implements Node {
        final int value;

        Leaf(int value) {
            this.value = value;
        }

        public <R> R accept(Visitor<R> v) {
            return v.leaf(value);
        }
    }

    static class Branch implements Node {
        final Node left, right;

        Branch(Node left, Node right) {
            this.left = left;
            this.right = right;
        }

        public <R> R accept(Visitor<R> v) {
            return v.branch(left, right);
        }
    }

    // Observer.
    static class EventBus {
        private final Map<String, List<Consumer<String>>> listeners = new LinkedHashMap<>();

        Runnable subscribe(String topic, Consumer<String> l) {
            listeners.computeIfAbsent(topic, t -> new ArrayList<>()).add(l);
            return () -> listeners.get(topic).remove(l);
        }

        int publish(String topic, String payload) {
            List<Consumer<String>> ls = listeners.getOrDefault(topic, List.of());
            for (Consumer<String> l : new ArrayList<>(ls)) {
                l.accept(payload);
            }
            return ls.size();
        }
    }

    // Strategy and singleton.
    enum Pricing {
        STANDARD {
            long price(long cents, int qty) {
                return cents * qty;
            }
        },
        BULK {
            long price(long cents, int qty) {
                return qty >= 10 ? cents * qty * 9 / 10 : cents * qty;
            }
        };

        abstract long price(long cents, int qty);
    }

    static final class Registry {
        private static Registry instance;
        private final List<String> entries = new ArrayList<>();
        static int constructions;

        private Registry() {
            constructions++;
        }

        static Registry get() {
            if (instance == null) {
                instance = new Registry();
            }
            return instance;
        }
    }

    public static void main(String[] args) {
        Request r = Request.to("http://x/api").method("POST").header("Accept", "json").header("X-Id", "7").timeout(5).build();
        Request d = Request.to("http://x").build();
        System.out.println(r + " | " + d + " | " + r.headers.get("Accept"));
        try {
            Request.to("u").timeout(0);
        } catch (IllegalArgumentException e) {
            System.out.println(e.getMessage());
        }
        Node tree = new Branch(new Branch(new Leaf(1), new Leaf(2)), new Branch(new Leaf(3), new Branch(new Leaf(4), new Leaf(5))));
        int sum = tree.accept(new Visitor<Integer>() {
            public Integer leaf(int value) {
                return value;
            }

            public Integer branch(Node left, Node right) {
                return left.accept(this) + right.accept(this);
            }
        });
        String shown = tree.accept(new Visitor<String>() {
            public String leaf(int value) {
                return String.valueOf(value);
            }

            public String branch(Node left, Node right) {
                return "(" + left.accept(this) + " " + right.accept(this) + ")";
            }
        });
        int depth = tree.accept(new Visitor<Integer>() {
            public Integer leaf(int value) {
                return 0;
            }

            public Integer branch(Node left, Node right) {
                return 1 + Math.max(left.accept(this), right.accept(this));
            }
        });
        System.out.println(sum + " " + shown + " " + depth);
        EventBus bus = new EventBus();
        List<String> log = new ArrayList<>();
        Runnable unsubA = bus.subscribe("orders", p -> log.add("A:" + p));
        bus.subscribe("orders", p -> log.add("B:" + p.toUpperCase()));
        bus.subscribe("audit", log::add);
        int n1 = bus.publish("orders", "o1");
        unsubA.run();
        int n2 = bus.publish("orders", "o2");
        int n3 = bus.publish("nobody", "x");
        bus.publish("audit", "done");
        System.out.println(log + " " + n1 + n2 + n3);
        Registry.get().entries.add("first");
        Registry.get().entries.add("second");
        System.out.println(Pricing.STANDARD.price(250, 12) + " " + Pricing.BULK.price(250, 12) + " " + Pricing.BULK.price(250, 9) + " " + Pricing.valueOf("BULK").getClass().getSuperclass().getSimpleName() + " " + Pricing.BULK.getDeclaringClass().getSimpleName() + " " + Registry.get().entries + " " + Registry.constructions + " " + (Registry.get() == Registry.get()));
    }
}
