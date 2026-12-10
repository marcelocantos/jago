package cases.adv_clinit_exception;

// A static initialiser that throws: ExceptionInInitializerError the first
// time, NoClassDefFoundError after, and the class's other members stay
// unusable.
public class Main {
    static int calls;
    static class Bad {
        static int v = compute();
        static int compute() { calls++; if (calls < 5) throw new IllegalStateException("init " + calls); return 1; }
        static int get() { return v; }
    }

    public static void main(String[] args) {
        for (int i = 0; i < 3; i++) {
            try {
                System.out.println(Bad.get());
            } catch (ExceptionInInitializerError e) {
                System.out.println("EIIE " + e.getCause().getMessage());
            } catch (NoClassDefFoundError e) {
                System.out.println("NCDFE " + calls);
            }
        }
    }
}
