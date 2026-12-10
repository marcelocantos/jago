package cases.adv_eval_compound_array;

// Evaluation order of compound assignment to an array element: array
// reference, index, then the right-hand side; the null and bounds checks
// happen after the right-hand side is evaluated (JLS 15.26.2).
public class Main {
    static StringBuilder log = new StringBuilder();
    static int[] arr(String t, int[] a) { log.append(t); return a; }
    static int idx(String t, int i) { log.append(t); return i; }
    static int val(String t, int v) { log.append(t); return v; }

    public static void main(String[] args) {
        int[] a = {1, 2, 3};
        arr("A", a)[idx("I", 1)] += val("V", 10);
        System.out.println(log + " " + a[1]);
        log.setLength(0);
        try {
            arr("A", null)[idx("I", 0)] += val("V", 1);
        } catch (NullPointerException e) {
            System.out.println(log + " NPE");
        }
        log.setLength(0);
        try {
            arr("A", a)[idx("I", 7)] -= val("V", 1);
        } catch (ArrayIndexOutOfBoundsException e) {
            System.out.println(log + " " + e.getMessage());
        }
        log.setLength(0);
        int i = 0;
        a[i++] = a[i] + (i = 2);
        System.out.println(a[0] + " " + a[1] + " " + i);
        int j = 1;
        j += j++ + ++j;
        System.out.println(j);
        long[] l = {Long.MAX_VALUE};
        l[0] += 1;
        System.out.println(l[0]);
        char[] c = {'a'};
        c[0] += 1.7;
        System.out.println((int) c[0]);
    }
}
