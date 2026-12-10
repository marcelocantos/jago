package cases.exc_static_init_fail;

public class Main {
    static class BadStatic {
        static int VAL = fail();
        static int fail() {
            throw new IllegalStateException("clinit boom");
        }
    }

    public static void main(String[] args) {
        try {
            System.out.println(BadStatic.VAL);
        } catch (Throwable t) {
            System.out.println("first: " + t.getClass().getName()
                + " cause=" + (t.getCause() == null ? "null" : t.getCause().getClass().getName() + ":" + t.getCause().getMessage()));
        }
        try {
            System.out.println(BadStatic.VAL);
        } catch (Throwable t) {
            System.out.println("second: " + t.getClass().getName()
                + " hasCause=" + (t.getCause() != null));
        }
        try {
            new BadStatic();
        } catch (Throwable t) {
            System.out.println("third: " + t.getClass().getName());
        }
    }
}
