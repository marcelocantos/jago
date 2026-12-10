package r3;

/** Methods javac generates, next to methods a person wrote with the same names. */
public class Generated {
    static class Gen<T> {
        T id(T t) {
            return t;
        }

        static <E extends Number> E num(E e) {
            return e;
        }
    }

    static class Sub extends Gen<String> {
        @Override
        String id(String t) {
            return t.trim();
        }
    }

    record Own(int a, String b) {
        public int a() {
            return a + tick("ownA");
        }

        public boolean equals(Object o) {
            return tick("ownEq") == 0;
        }

        public String toString() {
            return "own";
        }
    }

    static class NotEnum {
        static NotEnum[] values() {
            return new NotEnum[0];
        }

        static NotEnum valueOf(String s) {
            return null;
        }
    }

    void lambda() {
        Runnable r = () -> tick("lam");
        r.run();
    }

    static int tick(String s) {
        return s.length();
    }
}
