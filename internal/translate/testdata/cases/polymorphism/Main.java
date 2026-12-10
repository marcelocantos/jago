package cases.polymorphism;

import java.util.ArrayList;
import java.util.List;

public class Main {
    static class Animal {
        String name = "animal";
        static String kind = "Animal";

        Animal() {
            describe("ctor");
        }

        String sound() {
            return "...";
        }

        String speak() {
            return name + " says " + sound();
        }

        static String category() {
            return "static animal";
        }

        void describe(String when) {
            log.add(when + ":Animal(" + name + ")");
        }

        Animal self() {
            return this;
        }

        Number weight() {
            return 1;
        }
    }

    static class Dog extends Animal {
        String name = "dog";
        static String kind = "Dog";
        int tricks = 3;

        @Override
        String sound() {
            return "woof";
        }

        static String category() {
            return "static dog";
        }

        @Override
        void describe(String when) {
            log.add(when + ":Dog(" + name + "," + tricks + ")");
        }

        @Override
        Dog self() {
            return this;
        }

        @Override
        Integer weight() {
            return 30;
        }

        String fetch() {
            return "fetching with " + super.name + "/" + this.name + "/" + ((Animal) this).name;
        }
    }

    static class Puppy extends Dog {
        @Override
        String sound() {
            return super.sound() + "!";
        }

        @Override
        String speak() {
            return "puppy: " + super.speak();
        }

        @Override
        Puppy self() {
            return this;
        }
    }

    static abstract class Shape {
        abstract double area();

        double doubled() {
            return 2 * area();
        }

        @Override
        public String toString() {
            return getClass().getSimpleName() + "[" + area() + "]";
        }
    }

    static class Rect extends Shape {
        final double w, h;

        Rect(double w, double h) {
            this.w = w;
            this.h = h;
        }

        double area() {
            return w * h;
        }
    }

    static class Sq extends Rect {
        Sq(double s) {
            super(s, s);
        }

        @Override
        double doubled() {
            return super.doubled() + 0.5;
        }
    }

    static final List<String> log = new ArrayList<>();

    static String which(Animal a) {
        return "animal";
    }

    static String which(Dog d) {
        return "dog";
    }

    static String which(Object o) {
        return "object";
    }

    public static void main(String[] args) {
        Animal a = new Animal();
        Animal d = new Dog();
        Dog dd = (Dog) d;
        Animal p = new Puppy();
        System.out.println(log);
        System.out.println(a.speak() + " | " + d.speak() + " | " + p.speak() + " | " + d.name + " " + dd.name + " " + ((Animal) dd).name + " " + p.name + " " + ((Dog) p).name + " | " + dd.fetch());
        System.out.println(Animal.kind + Dog.kind + " " + Animal.category() + " " + Dog.category() + " " + which(a) + which(d) + which(dd) + which((Object) dd) + which(p) + which((Dog) p) + " " + d.self().getClass().getSimpleName() + " " + dd.self().tricks + " " + p.self().sound() + " " + ((Puppy) p).self().tricks + " " + a.weight() + d.weight() + " " + dd.weight().getClass().getSimpleName() + " " + (d.weight() instanceof Integer));
        List<Shape> shapes = List.of(new Rect(2, 3), new Sq(2), new Shape() {
            double area() {
                return 1.5;
            }
        });
        StringBuilder sb = new StringBuilder();
        for (Shape s : shapes) {
            sb.append(s.doubled()).append(' ').append(s instanceof Rect).append(s instanceof Sq).append(' ');
        }
        System.out.println(sb + "" + shapes.get(0) + " " + shapes.get(1) + " " + shapes.get(2).area());
        Object[] things = {a, d, p, "str", 3, null, shapes.get(1)};
        StringBuilder kinds = new StringBuilder();
        for (Object o : things) {
            if (o instanceof Puppy pup) {
                kinds.append("puppy:").append(pup.sound());
            } else if (o instanceof Dog dog) {
                kinds.append("dog:").append(dog.tricks);
            } else if (o instanceof Animal an) {
                kinds.append("animal:").append(an.sound());
            } else if (o instanceof CharSequence cs) {
                kinds.append("chars:").append(cs.length());
            } else if (o instanceof Number num) {
                kinds.append("num:").append(num.intValue());
            } else {
                kinds.append(o == null ? "null" : o.getClass().getSimpleName());
            }
            kinds.append(' ');
        }
        System.out.println(kinds);
        try {
            Dog notDog = (Dog) a;
            System.out.println(notDog);
        } catch (ClassCastException e) {
            System.out.println("Animal is not Dog");
        }
        try {
            Object o = shapes.get(0);
            Sq sq = (Sq) o;
            System.out.println(sq);
        } catch (ClassCastException e) {
            System.out.println("Rect is not Sq");
        }
        Animal nullAnimal = null;
        Dog castNull = (Dog) nullAnimal;
        System.out.println(castNull + " " + (nullAnimal instanceof Animal) + " " + (d instanceof Animal) + " " + (d.getClass() == Dog.class) + " " + (p.getClass() == Dog.class) + " " + (p.getClass().getSuperclass() == Dog.class) + " " + d.getClass().getName());
    }
}
