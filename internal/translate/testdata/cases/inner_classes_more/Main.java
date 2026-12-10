package cases.inner_classes_more;

import java.util.ArrayList;
import java.util.Iterator;
import java.util.List;
import java.util.function.IntSupplier;
import java.util.function.Supplier;

public class Main {
    private int counter = 100;
    private final String label;
    private static int created;

    Main(String label) {
        this.label = label;
        created++;
    }

    class Inner {
        int counter = 5;

        int outerCounter() {
            return Main.this.counter;
        }

        int bump() {
            counter++;
            Main.this.counter += 10;
            return counter + Main.this.counter;
        }

        class Deep {
            String describe() {
                return label + "/" + counter + "/" + Main.this.counter + "/" + Inner.this.counter + "/" + secret();
            }
        }
    }

    private String secret() {
        return "secret-" + label;
    }

    static class Nested {
        final int id = ++created;

        static String kind() {
            return "nested";
        }
    }

    interface Greeter {
        String greet(String who);
    }

    Greeter greeter(String greeting) {
        class Local implements Greeter {
            int uses;

            @Override
            public String greet(String who) {
                uses++;
                return greeting + ", " + who + " from " + label + " #" + uses + " (" + counter + ")";
            }
        }
        return new Local();
    }

    Iterator<Integer> countdown(int from) {
        return new Iterator<>() {
            int next = from;

            {
                counter++;
            }

            @Override
            public boolean hasNext() {
                return next > 0;
            }

            @Override
            public Integer next() {
                return next-- * counter;
            }
        };
    }

    static abstract class Template {
        final String name;
        final List<String> steps = new ArrayList<>();

        Template(String name) {
            this.name = name;
            steps.add("ctor " + name);
        }

        abstract String body();

        String run() {
            steps.add("run");
            return name + ":" + body();
        }
    }

    List<Supplier<String>> suppliers() {
        List<Supplier<String>> out = new ArrayList<>();
        for (int i = 0; i < 3; i++) {
            final int n = i;
            out.add(() -> label + n + ":" + counter);
            out.add(new Supplier<String>() {
                final int captured = n * 10;

                @Override
                public String get() {
                    return "anon" + captured + ":" + Main.this.counter + ":" + this.captured;
                }
            });
        }
        return out;
    }

    IntSupplier adder(int base) {
        int[] total = {base};
        return () -> total[0] += counter;
    }

    public static void main(String[] args) {
        Main a = new Main("A");
        Main b = new Main("B");
        Main.Inner ai = a.new Inner();
        Main.Inner bi = b.new Inner();
        Main.Inner.Deep deep = ai.new Deep();
        System.out.println(ai.outerCounter() + " " + ai.bump() + " " + ai.bump() + " " + bi.bump() + " " + a.counter + " " + b.counter + " " + deep.describe() + " " + bi.new Deep().describe());
        Nested n1 = new Nested();
        Nested n2 = new Main.Nested();
        System.out.println(n1.id + " " + n2.id + " " + Nested.kind() + " " + created + " " + ai.getClass().getName() + " " + deep.getClass().getSimpleName() + " " + n1.getClass().getName());
        Greeter g = a.greeter("Hello");
        a.counter = 1;
        System.out.println(g.greet("x") + " | " + g.greet("y") + " | " + b.greeter("Hi").greet("z") + " | " + g.getClass().getSimpleName() + " " + g.getClass().getName());
        StringBuilder sb = new StringBuilder();
        for (Iterator<Integer> it = a.countdown(3); it.hasNext();) {
            sb.append(it.next()).append(' ');
            a.counter++;
        }
        System.out.println(sb + "" + a.counter);
        String prefix = "pre";
        Template t = new Template("tmpl") {
            int calls;

            {
                steps.add("init block " + name);
            }

            @Override
            String body() {
                calls++;
                return prefix + calls + b.label;
            }
        };
        System.out.println(t.run() + " " + t.run() + " " + t.steps + " " + t.getClass().getSimpleName().isEmpty() + " " + (t.getClass().getSuperclass() == Template.class));
        List<Supplier<String>> ss = b.suppliers();
        b.counter = 7;
        StringBuilder all = new StringBuilder();
        for (Supplier<String> s : ss) {
            all.append(s.get()).append(' ');
        }
        IntSupplier add = b.adder(1);
        System.out.println(all + "" + add.getAsInt() + " " + add.getAsInt() + " " + b.adder(100).getAsInt());
        Runnable r = () -> {
            class InLambda {
                String who() {
                    return "in-lambda " + a.label + b.label;
                }
            }
            System.out.println(new InLambda().who());
        };
        r.run();
        Object o = new Object() {
            int field = 3;

            @Override
            public String toString() {
                return "anonymous object " + field * created;
            }
        };
        System.out.println(o);
    }
}
