package cases.adv_ternary_types;

// The conditional operator's type: numeric promotion between branches
// (int and char, Integer and Double), a null branch keeping the boxed
// type, short and byte constants fitting, and unboxing of a null box.
public class Main {
    public static void main(String[] args) {
        boolean t = true, f = false;
        char c = 'x';
        int i = 0;
        System.out.println(t ? c : 0);
        System.out.println(t ? c : i);
        System.out.println(f ? 1 : 'y');
        Integer bi = 1;
        Double bd = 2.0;
        Object o = t ? bi : bd;
        System.out.println(o + " " + o.getClass().getSimpleName());
        Object o2 = t ? bi : null;
        System.out.println(o2.getClass().getSimpleName());
        short s = 5;
        byte b = 3;
        System.out.println((t ? s : b) + " " + (Object) (t ? s : b));
        Integer nul = null;
        try { int r = f ? 1 : nul; } catch (NullPointerException e) { System.out.println("NPE"); }
        long l = t ? 1 : 2L;
        System.out.println(l + " " + (t ? 'a' : "s") + " " + (t ? 1 : 2.0));
    }
}
