package cases.inheritance;

public class Main {
    static abstract class Shape {
        protected final String name;
        static int created = 0;

        Shape(String name) {
            this.name = name;
            created++;
            System.out.println("Shape(" + name + ") describes as " + describe());
        }

        abstract double area();

        String describe() {
            return name + " with area " + area();
        }

        public String toString() {
            return "Shape[" + describe() + "]";
        }
    }

    static class Rect extends Shape {
        final double w, h;

        Rect(double w, double h) {
            this("rect", w, h);
        }

        protected Rect(String name, double w, double h) {
            super(name);
            this.w = w;
            this.h = h;
        }

        double area() {
            return w * h;
        }
    }

    static class Square extends Rect {
        String note = "initialised";

        Square(double side) {
            super("square", side, side);
        }

        @Override
        String describe() {
            return "square(" + note + ") " + super.describe();
        }
    }

    static class Base {
        String who() {
            return "base";
        }

        String greet() {
            return "hello from " + who();
        }

        static String kind() {
            return "Base.kind";
        }

        private String secret() {
            return "base secret";
        }

        String reveal() {
            return secret();
        }
    }

    static class Derived extends Base {
        @Override
        String who() {
            return "derived";
        }

        static String kind() {
            return "Derived.kind";
        }

        private String secret() {
            return "derived secret";
        }

        String both() {
            return super.who() + "+" + who();
        }
    }

    static class MoreDerived extends Derived {
        @Override
        String who() {
            return "more/" + super.who();
        }
    }

    static class Field {
        String value = "parent field";
        String get() {
            return value;
        }
    }

    static class FieldChild extends Field {
        String value = "child field";
        String both() {
            return value + " / " + super.value + " / " + ((Field) this).value + " / " + get();
        }
    }

    public static void main(String[] args) {
        Shape r = new Rect(2, 3);
        Shape s = new Square(4);
        System.out.println(r);
        System.out.println(s);
        System.out.println(Shape.created);
        Base b = new Derived();
        System.out.println(b.who());
        System.out.println(b.greet());
        System.out.println(b.reveal());
        System.out.println(Base.kind() + " " + Derived.kind());
        System.out.println(((Derived) b).both());
        Base m = new MoreDerived();
        System.out.println(m.greet());
        System.out.println(m instanceof Derived);
        System.out.println(m instanceof MoreDerived);
        System.out.println(b instanceof MoreDerived);
        Object o = m;
        Derived dd = (Derived) o;
        System.out.println(dd.both());
        try {
            MoreDerived bad = (MoreDerived) b;
            System.out.println(bad);
        } catch (ClassCastException e) {
            System.out.println(e.getMessage());
        }
        System.out.println(b.getClass().getName());
        System.out.println(b.getClass().getSimpleName());
        System.out.println(m.getClass() == MoreDerived.class);
        System.out.println(b.getClass() == m.getClass());
        FieldChild fc = new FieldChild();
        System.out.println(fc.both());
        Field asParent = fc;
        System.out.println(asParent.value);
        System.out.println(b.equals(b) + " " + b.equals(m));
        System.out.println(b.hashCode() == b.hashCode());
        Base[] all = {new Base(), b, m};
        for (Base x : all) {
            System.out.println(x.who());
        }
    }
}
