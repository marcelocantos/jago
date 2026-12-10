package cases.erasure_bridges;

import java.util.*;
import java.util.function.*;

/** Casts at the boundary of generic application types: bridges, bounds, wildcards. */
public class Main {
    interface Repo<T> {
        T find(int i);
        void save(T t);
        default T first() { return find(0); }
    }

    static class StrRepo implements Repo<String> {
        final List<String> items = new ArrayList<>();
        public String find(int i) { return items.get(i); }
        public void save(String s) { items.add(s); }
    }

    static class Money implements Comparable<Money> {
        final int cents;
        Money(int c) { cents = c; }
        public int compareTo(Money o) { return Integer.compare(cents, o.cents); }
        public String toString() { return "$" + cents; }
    }

    static class Animal { public String toString() { return "animal"; } }
    static class Dog extends Animal { public String toString() { return "dog"; } void bark() { System.out.println("woof"); } }
    static class Cat extends Animal { public String toString() { return "cat"; } }

    static abstract class Handler<T extends Animal> {
        abstract void handle(T t);
        void handleAny(Animal a) { handle(cast(a)); }
        @SuppressWarnings("unchecked")
        T cast(Animal a) { return (T) a; }
    }

    static class DogHandler extends Handler<Dog> {
        void handle(Dog d) { d.bark(); }
    }

    static class Holder<T extends Animal> {
        T animal;
        Holder(T a) { animal = a; }
        T get() { return animal; }
    }

    static <T extends Animal> T pick(List<? extends Animal> l, int i, Class<T> k) {
        @SuppressWarnings("unchecked") T t = (T) l.get(i);
        return t;
    }

    static void check(String name, Runnable r) {
        try {
            r.run();
            System.out.println(name + ": no exception");
        } catch (RuntimeException e) {
            System.out.println(name + ": " + e.getClass().getSimpleName() + " " + e.getMessage());
        }
    }

    @SuppressWarnings({"rawtypes", "unchecked"})
    public static void main(String[] args) {
        Repo raw = new StrRepo();
        raw.save("a");
        check("bridge-save", () -> raw.save(Integer.valueOf(5)));
        check("bridge-save-ok", () -> { raw.save("b"); System.out.println(raw.find(1)); });
        check("bridge-first", () -> { Object o = raw.first(); System.out.println("first=" + o); });
        Repo<String> typed = new StrRepo();
        typed.save("x");
        check("typed-find", () -> { String s = typed.find(0); System.out.println(s); });

        List<Money> ms = new ArrayList<>(List.of(new Money(5), new Money(2)));
        Collections.sort(ms);
        System.out.println(ms);
        List rawMs = new ArrayList<>(List.of(new Money(5), "str"));
        check("sort-bridge", () -> Collections.sort(rawMs));
        Comparable rc = new Money(1);
        check("compare-bridge", () -> System.out.println(rc.compareTo("zzz")));
        Comparable rs = "abc";
        check("compare-string", () -> System.out.println(rs.compareTo(Integer.valueOf(1))));

        Handler<Dog> dh = new DogHandler();
        check("handler-ok", () -> dh.handleAny(new Dog()));
        check("handler-bad", () -> dh.handleAny(new Cat()));
        Handler rawH = dh;
        check("handler-raw", () -> rawH.handle(new Cat()));

        Holder<Dog> hd = new Holder<>(new Dog());
        Holder rawHolder = hd;
        rawHolder.animal = new Cat();
        check("holder-field", () -> { Dog d = hd.animal; System.out.println(d); });
        check("holder-get", () -> { Dog d = hd.get(); System.out.println(d); });
        check("holder-get-Animal", () -> { Animal d = hd.get(); System.out.println(d); });
        check("holder-get-Object", () -> { Object d = hd.get(); System.out.println(d); });
        check("holder-call", () -> hd.get().bark());
        check("holder-field-call", () -> hd.animal.bark());
        check("holder-toString", () -> System.out.println(hd.get().toString()));

        List<Animal> animals = new ArrayList<>(List.of(new Cat()));
        check("pick-Dog", () -> { Dog d = pick(animals, 0, Dog.class); System.out.println(d); });
        check("pick-Animal", () -> { Animal d = pick(animals, 0, Animal.class); System.out.println(d); });
        check("pick-chain", () -> pick(animals, 0, Dog.class).bark());
        List<? extends Animal> wild = animals;
        check("wild-Dog", () -> { Dog d = (Dog) wild.get(0); System.out.println(d); });
        check("wild-Animal", () -> { Animal d = wild.get(0); System.out.println(d); });

        Map<String, List<Dog>> byName = new HashMap<>();
        byName.put("a", new ArrayList<>());
        ((List) byName.get("a")).add(new Cat());
        check("nested-get", () -> { Dog d = byName.get("a").get(0); System.out.println(d); });
        check("nested-foreach", () -> { for (Dog d : byName.get("a")) System.out.println(d); });
        check("nested-foreach-Animal", () -> { for (Animal d : byName.get("a")) System.out.println(d); });
        check("nested-stream", () -> byName.get("a").stream().forEach(Dog::bark));
        check("nested-lambda", () -> byName.get("a").forEach(d -> d.bark()));
        check("nested-lambda-Animal", () -> byName.get("a").forEach(d -> System.out.println(((Animal) d))));
        Optional<Dog> od = Optional.of(new Dog());
        Optional rawOpt = Optional.of(new Cat());
        Optional<Dog> bad = rawOpt;
        check("optional-get", () -> { Dog d = bad.get(); System.out.println(d); });
        check("optional-orElse", () -> { Dog d = bad.orElse(null); System.out.println(d); });
        check("optional-map", () -> bad.map(d -> d.toString()).ifPresent(System.out::println));
        check("optional-ifPresent", () -> bad.ifPresent(d -> System.out.println("present " + d)));
        check("optional-ifPresent-Object", () -> bad.ifPresent((Object d) -> System.out.println("present " + d)));
        BiFunction<Dog, Dog, Dog> bf = (a, b) -> a;
        BiFunction rawBf = bf;
        check("bifunction-raw", () -> rawBf.apply(new Dog(), new Cat()));
        check("bifunction-raw-ok", () -> System.out.println(rawBf.apply(new Dog(), new Dog())));
    }
}
