package cases.covariance_reviewer;

import java.util.*;

public class Main {
    static void mutateVarargs(Object... items) {
        items[0] = "changed";
    }

    public static void main(String[] args) {
        // 1. Varargs covariance mutation
        String[] s1 = {"orig", "two"};
        mutateVarargs((Object[]) s1);
        System.out.println("after varargs mutate: s1[0]=" + s1[0]);

        // 2. Hidden covariance via Object cast to Object[] and storing Integer -> ArrayStoreException!
        String[] s2 = {"hello", "world"};
        Object asObj = s2;
        System.out.println("instanceof Object[]: str=" + (asObj instanceof Object[])
            + " int[]=" + (((Object) new int[]{1}) instanceof Object[])
            + " Integer[]=" + (((Object) new Integer[]{1}) instanceof Object[]));
        Object[] oa = (Object[]) asObj;
        oa[0] = "mutated";
        System.out.println("write-through via Object[]: s2[0]=" + s2[0]);
        try {
            oa[1] = Integer.valueOf(99);
            System.out.println("NO ArrayStoreException! oa[1]=" + oa[1] + " s2[1]=" + s2[1]);
        } catch (ArrayStoreException e) {
            System.out.println("ArrayStoreException: " + e.getClass().getSimpleName());
        }
    }
}
