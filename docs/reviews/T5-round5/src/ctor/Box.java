package ctor;

/** A private constructor called from a nested class and an inner
 *  class. javac adds Box(int, Box$1) and an empty synthetic Box$1. */
public class Box {
    private final int n;

    private Box(int n) {
        this.n = n;
    }

    public Box() {
        this.n = 0;
    }

    public int value() {
        return n;
    }

    public static class Nested {
        public Box make() {
            return new Box(4);
        }
    }

    public class Inner {
        public Box make() {
            return new Box(3);
        }
    }
}
