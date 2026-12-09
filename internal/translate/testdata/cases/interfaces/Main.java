package cases.interfaces;

import java.util.ArrayList;
import java.util.List;

public class Main {
    interface Named {
        String name();

        default String greeting() {
            return "Hello, " + name() + suffix();
        }

        default String suffix() {
            return "!";
        }

        static Named of(String n) {
            return () -> n;
        }
    }

    interface Polite extends Named {
        @Override
        default String suffix() {
            return ", pleased to meet you.";
        }
    }

    interface Scored {
        int MAX = 100;
        List<String> LOG = new ArrayList<>();

        int score();

        default boolean passed() {
            return score() * 2 >= MAX;
        }
    }

    static class Person implements Named {
        private final String n;

        Person(String n) {
            this.n = n;
        }

        public String name() {
            return n;
        }
    }

    static class Student extends Person implements Polite, Scored {
        private final int s;

        Student(String n, int s) {
            super(n);
            this.s = s;
        }

        public int score() {
            return s;
        }

        @Override
        public String greeting() {
            return Polite.super.greeting() + " (student)";
        }
    }

    static abstract class Animal implements Named {
        public String toString() {
            return "Animal " + name() + ": " + greeting();
        }
    }

    static class Dog extends Animal {
        public String name() {
            return "Rex";
        }

        public String suffix() {
            return " woof";
        }
    }

    static String describe(Named n) {
        return n.greeting();
    }

    public static void main(String[] args) {
        Named p = new Person("Ann");
        Student st = new Student("Bob", 60);
        Named anon = Named.of("Zed");
        System.out.println(describe(p));
        System.out.println(describe(st));
        System.out.println(describe(anon));
        System.out.println(st.passed());
        System.out.println(new Student("Cy", 10).passed());
        System.out.println(Scored.MAX);
        Scored.LOG.add("x");
        System.out.println(Scored.LOG.size());
        Scored sc = st;
        System.out.println(sc.score());
        System.out.println(sc instanceof Named);
        System.out.println(p instanceof Scored);
        Object o = st;
        Polite pol = (Polite) o;
        System.out.println(pol.suffix());
        try {
            Scored bad = (Scored) (Object) p;
            System.out.println(bad.score());
        } catch (ClassCastException e) {
            System.out.println(e.getMessage());
        }
        Animal a = new Dog();
        System.out.println(a);
        Named viaAbstract = a;
        System.out.println(viaAbstract.name());
        List<Named> all = new ArrayList<>();
        all.add(p);
        all.add(st);
        all.add(a);
        all.add(anon);
        for (Named n : all) {
            System.out.println(n.name() + " -> " + n.suffix());
        }
        Named nothing = null;
        try {
            System.out.println(nothing.name());
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
    }
}
