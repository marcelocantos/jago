package cases.nested_classes;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;

public class Main {
    private int counter = 10;
    private static int shared = 100;
    private final String name;

    Main(String name) {
        this.name = name;
    }

    class Inner {
        int id;

        Inner(int id) {
            this.id = id;
            counter++;
        }

        String show() {
            return name + "#" + id + " counter=" + counter + " shared=" + shared;
        }

        class Deep {
            String show() {
                return "deep " + id + " of " + Main.this.name + " c=" + counter;
            }
        }
    }

    static class Nested {
        final int v;

        Nested(int v) {
            this.v = v;
            shared++;
        }

        int twice() {
            return v * 2 + shared;
        }
    }

    interface Greeter {
        String greet(String who);
    }

    Greeter greeter(String prefix) {
        int local = prefix.length();
        return new Greeter() {
            int calls = 0;

            @Override
            public String greet(String who) {
                calls++;
                return prefix + " " + who + " from " + name + " (" + calls + "," + local + "," + counter + ")";
            }
        };
    }

    static List<String> sorted(List<String> in) {
        List<String> out = new ArrayList<>(in);
        out.sort(new Comparator<String>() {
            @Override
            public int compare(String a, String b) {
                int d = a.length() - b.length();
                return d != 0 ? d : a.compareTo(b);
            }
        });
        return out;
    }

    String localClass(int base) {
        class Adder {
            final int extra;

            Adder(int extra) {
                this.extra = extra;
            }

            int sum() {
                return base + extra + counter;
            }
        }
        Adder a = new Adder(5);
        Adder b = new Adder(7);
        return a.sum() + "," + b.sum();
    }

    static abstract class Task {
        abstract String run();

        String twice() {
            return run() + run();
        }
    }

    public static void main(String[] args) {
        Main m = new Main("outer");
        Main.Inner i1 = m.new Inner(1);
        Inner i2 = m.new Inner(2);
        System.out.println(i1.show());
        System.out.println(i2.show());
        Inner.Deep deep = i2.new Deep();
        System.out.println(deep.show());
        Nested n = new Nested(4);
        System.out.println(n.twice());
        Greeter g = m.greeter("hi");
        System.out.println(g.greet("ann"));
        m.counter = 50;
        System.out.println(g.greet("bob"));
        System.out.println(sorted(List.of("ccc", "a", "bb", "aa", "b")));
        System.out.println(m.localClass(100));
        int[] box = {0};
        String tag = "t";
        Task t = new Task() {
            String run() {
                box[0]++;
                return tag + box[0];
            }
        };
        System.out.println(t.twice());
        System.out.println(box[0]);
        Runnable r = new Runnable() {
            public void run() {
                System.out.println("anonymous runnable " + tag);
            }
        };
        r.run();
        Object o = new Object() {
            @Override
            public String toString() {
                return "custom object";
            }
        };
        System.out.println(o);
        System.out.println(i1.getClass().getName());
        System.out.println(n.getClass().getName());
        System.out.println(g.getClass().getName());
        System.out.println(n.getClass().getSimpleName() + "|" + g.getClass().getSimpleName() + "|");
    }
}
