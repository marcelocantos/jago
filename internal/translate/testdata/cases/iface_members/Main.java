package cases.iface_members;

import java.util.ArrayList;
import java.util.List;

public class Main {
    interface Named {
        String PREFIX = "<";
        int LIMIT = 3 * 7;

        String name();

        default String display() {
            return decorate(name());
        }

        private String decorate(String s) {
            return PREFIX + s + suffix();
        }

        private static String suffix() {
            return ">";
        }

        static Named of(String n) {
            return () -> n;
        }
    }

    interface Loud {
        default String display() {
            return "LOUD";
        }

        default String shout() {
            return display().toUpperCase() + "!";
        }
    }

    static class Both implements Named, Loud {
        public String name() {
            return "both";
        }

        @Override
        public String display() {
            return Named.super.display() + "+" + Loud.super.display();
        }
    }

    static abstract class Base implements Named {
        @Override
        public String display() {
            return "base:" + Named.super.display();
        }
    }

    static class Derived extends Base implements Loud {
        public String name() {
            return "derived";
        }

        @Override
        public String display() {
            return super.display() + "/" + Loud.super.display();
        }
    }

    interface Stack<T> {
        void push(T t);

        T pop();

        boolean isEmpty();

        default T popOr(T fallback) {
            return isEmpty() ? fallback : pop();
        }

        default Stack<T> pushAll(List<? extends T> items) {
            for (T t : items) {
                push(t);
            }
            return this;
        }
    }

    static class ListStack<T> implements Stack<T> {
        private final List<T> items = new ArrayList<>();

        public void push(T t) {
            items.add(t);
        }

        public T pop() {
            return items.remove(items.size() - 1);
        }

        public boolean isEmpty() {
            return items.isEmpty();
        }
    }

    interface Shape {
        double area();

        default int compareArea(Shape other) {
            return Double.compare(area(), other.area());
        }
    }

    enum Unit implements Shape {
        SMALL(1), LARGE(10);

        final double side;

        Unit(double side) {
            this.side = side;
        }

        public double area() {
            return side * side;
        }
    }

    public static void main(String[] args) {
        Named plain = Named.of("plain");
        System.out.println(plain.display() + " " + plain.name() + " " + Named.PREFIX + Named.LIMIT + " " + new Both().display() + " " + new Both().shout() + " " + new Derived().display() + " " + new Derived().shout());
        Named anon = new Named() {
            public String name() {
                return "anon";
            }

            public String display() {
                return "[" + Named.super.display() + "]";
            }
        };
        Loud loud = new Loud() {
        };
        System.out.println(anon.display() + " " + loud.shout() + " " + loud.display() + " " + (anon instanceof Loud) + " " + (new Derived() instanceof Loud) + " " + ((Named) new Derived()).display());
        Stack<String> stack = new ListStack<String>().pushAll(List.of("a", "b", "c"));
        System.out.println(stack.pop() + stack.popOr("z") + stack.pop() + stack.popOr("z") + stack.isEmpty());
        Shape unit = () -> 50;
        System.out.println(Unit.SMALL.compareArea(Unit.LARGE) + " " + Unit.LARGE.compareArea(unit) + " " + unit.compareArea(Unit.SMALL) + " " + Unit.LARGE.area());
    }
}
