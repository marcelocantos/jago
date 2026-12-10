package cases.r2_erasure_varargs_heap;

/** (Object[]) on a String[] held in Object: identity of the array, then a bad store. */
public class Main {
    public static void main(String[] args) {
        String[] s = {"a", "b"};
        Object held = s;
        try {
            Object[] a = (Object[]) held;
            System.out.println("same " + (a == held));
            try {
                a[0] = Integer.valueOf(1);
                System.out.println("stored " + s[0]);
            } catch (Throwable t) {
                System.out.println("store " + t.getClass().getName() + " kept=" + s[0]);
            }
            a[1] = "c";
            System.out.println("wrote " + s[1]);
        } catch (Throwable t) {
            System.out.println("cast " + t.getClass().getName() + ":" + t.getMessage());
        }
    }
}
