package r4;

/** Private access from an inner class and a static nested class.
 *  On the JDK 21 default this is nestmate access, not an accessor. */
public class NestAccess {
    private int secret = 1;
    private String name = "n";

    private void hidden() {}

    private NestAccess(int n) {
        this.secret = n;
    }

    public NestAccess() {}

    public class Inner {
        public int read() {
            hidden();
            return secret + name.length();
        }

        public NestAccess make() {
            return new NestAccess(3);
        }
    }

    public static class Nested {
        public int read(NestAccess o) {
            o.hidden();
            return o.secret + o.name.length();
        }

        public NestAccess make() {
            return new NestAccess(4);
        }
    }
}
