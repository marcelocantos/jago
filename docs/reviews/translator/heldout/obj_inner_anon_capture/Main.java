package cases.obj_inner_anon_capture;

public class Main {
    static class Outer {
        int x = 10;
        String label = "outer";

        class Mid {
            int x = 20;
            class Deep {
                int x = 30;
                String readAll() {
                    return "Deep=" + this.x + " Mid=" + Mid.this.x + " Outer=" + Outer.this.x + " lbl=" + label;
                }
                void mutateOuter(int delta) {
                    Outer.this.x += delta;
                }
            }
        }
    }

    static abstract class Greeter {
        final String prefix;
        Greeter(String prefix) { this.prefix = prefix; }
        abstract String greet(String name);
    }

    interface Counter {
        int next();
    }

    static String testLocalAndAnon(int base) {
        final int[] mut = {base};
        String tag = "T";

        class LocalCounter implements Counter {
            int step;
            LocalCounter(int step) { this.step = step; }
            @Override public int next() {
                mut[0] += step;
                return mut[0];
            }
            String describe() { return tag + ":" + mut[0]; }
        }

        LocalCounter lc = new LocalCounter(5);
        int a = lc.next();
        int b = lc.next();

        Greeter g = new Greeter("Hello") {
            int calls = 0;
            @Override String greet(String name) {
                calls++;
                mut[0] += calls;
                return prefix + " " + name + " (" + tag + "," + mut[0] + ")";
            }
        };

        String s1 = g.greet("World");
        String s2 = g.greet("Java");
        return a + "," + b + "|" + lc.describe() + "|" + s1 + "|" + s2;
    }

    public static void main(String[] args) {
        Outer o = new Outer();
        Outer.Mid m = o.new Mid();
        Outer.Mid.Deep d = m.new Deep();
        System.out.println(d.readAll());
        d.mutateOuter(7);
        System.out.println(d.readAll());
        System.out.println(testLocalAndAnon(100));
    }
}
