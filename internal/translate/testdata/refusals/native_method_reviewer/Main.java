package cases.native_method_reviewer;
public class Main {
    static native int nat();
    native void inst(String s, long l);
    public static native synchronized String sync(int[] a);
    interface Hooks { }
    static class Inner {
        native boolean flag();
    }
    public static void main(String[] args) { System.out.println("ok"); }
}
