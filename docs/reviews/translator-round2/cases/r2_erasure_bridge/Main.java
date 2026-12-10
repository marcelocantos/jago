package cases.r2_erasure_bridge;

/** A bridge on an override checkcasts a polluted superclass field. */
public class Main {
    static class G<T> {
        public T value;
        public T get() { return value; }
    }
    static class GS extends G<String> {
        @Override public String get() { return value; }
    }

    public static void main(String[] args) {
        GS gs = new GS();
        gs.value = "ok";
        G<String> typed = gs;
        G raw = gs;
        System.out.println("direct " + gs.get());
        raw.value = Integer.valueOf(5);
        try {
            System.out.println("bridge " + typed.get());
        } catch (Throwable t) {
            System.out.println("bridge " + t.getClass().getName());
        }
        try {
            System.out.println("override " + gs.get());
        } catch (Throwable t) {
            System.out.println("override " + t.getClass().getName());
        }
    }
}
