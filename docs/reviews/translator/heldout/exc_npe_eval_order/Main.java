package cases.exc_npe_eval_order;

import java.util.*;

public class Main {
    static final List<String> LOG = new ArrayList<>();

    static class Target {
        int f;
        int m(int a, int b) { LOG.add("m"); return a + b; }
    }

    static Target nullTarget() { LOG.add("recv"); return null; }
    static int[] nullArr() { LOG.add("arr"); return null; }
    static int[] okArr() { LOG.add("okArr"); return new int[2]; }
    static int arg(String name, int val) { LOG.add(name); return val; }

    public static void main(String[] args) {
        // 1. Call on null receiver: recv evaluated, then args evaluated, THEN NPE!
        LOG.clear();
        try {
            nullTarget().m(arg("a1", 1), arg("a2", 2));
        } catch (NullPointerException e) {
            System.out.println("call-npe: log=" + LOG);
        }

        // 2. Field assign on null receiver: recv evaluated, then rhs evaluated, THEN NPE!
        LOG.clear();
        try {
            nullTarget().f = arg("rhs", 42);
        } catch (NullPointerException e) {
            System.out.println("field-store-npe: log=" + LOG);
        }

        // 3. Array store on null array: arr evaluated, idx evaluated, rhs evaluated, THEN NPE!
        LOG.clear();
        try {
            nullArr()[arg("idx", 0)] = arg("val", 9);
        } catch (NullPointerException e) {
            System.out.println("arr-store-npe: log=" + LOG);
        }

        // 4. Array store out of bounds: arr, idx, val ALL evaluated before AIOOBE!
        LOG.clear();
        try {
            okArr()[arg("idx", 99)] = arg("val", 9);
        } catch (ArrayIndexOutOfBoundsException e) {
            System.out.println("arr-store-oob: log=" + LOG);
        }

        // 5. Binary operand eval order with mutation
        int x = 10;
        int res = x + (x = 5); // 10 + 5 = 15 in Java!
        System.out.println("bin-order: res=" + res + " x=" + x);
    }
}
