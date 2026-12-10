package cases.arr_multidim_clone;

import java.util.*;

public class Main {
    static final List<String> LOG = new ArrayList<>();
    static int dim(String label, int val) {
        LOG.add(label + "=" + val);
        return val;
    }

    static class BaseClone implements Cloneable {
        int a;
        BaseClone(int a) { this.a = a; }
        @Override public BaseClone clone() {
            try {
                return (BaseClone) super.clone();
            } catch (CloneNotSupportedException e) {
                throw new RuntimeException(e);
            }
        }
    }

    static class SubClone extends BaseClone {
        String b;
        SubClone(int a, String b) { super(a); this.b = b; }
    }

    static class NotCloneable {
        int x = 1;
        Object tryClone() throws CloneNotSupportedException {
            return super.clone();
        }
    }

    public static void main(String[] args) {
        // Multidimensional and jagged arrays
        int[][] m = new int[dim("d1", 2)][dim("d2", 3)];
        System.out.println("dims=" + LOG + " shape=" + m.length + "x" + m[0].length);
        m[1][2] = 99;
        int[][] mClone = m.clone();
        mClone[1][2] = 77; // shallow clone! m[1][2] MUST become 77!
        System.out.println("shallow: m[1][2]=" + m[1][2] + " sameOuter=" + (m == mClone) + " sameRow=" + (m[1] == mClone[1]));

        int[] p = {1, 2, 3};
        int[] pClone = p.clone();
        pClone[0] = 9;
        System.out.println("primClone: p[0]=" + p[0] + " pClone[0]=" + pClone[0]);

        String[][] s = new String[2][];
        s[0] = new String[]{"a", "b"};
        System.out.println("jagged: s[0]=" + Arrays.toString(s[0]) + " s[1]=" + s[1]);

        // NegativeArraySizeException with dimension evaluation order
        LOG.clear();
        try {
            int[][] bad = new int[dim("neg1", -1)][dim("neg2", 5)];
            System.out.println(bad.length);
        } catch (NegativeArraySizeException e) {
            System.out.println("negDim1: " + e.getClass().getSimpleName() + " log=" + LOG);
        }
        LOG.clear();
        try {
            int[][] bad = new int[dim("ok1", 2)][dim("neg2", -3)];
            System.out.println(bad.length);
        } catch (NegativeArraySizeException e) {
            System.out.println("negDim2: " + e.getClass().getSimpleName() + " log=" + LOG);
        }

        // Cloneable subclass via BaseClone.clone()
        SubClone sc = new SubClone(42, "hi");
        SubClone sc2 = (SubClone) sc.clone();
        sc2.a = 100;
        sc2.b = "bye";
        System.out.println("subClone: orig=(" + sc.a + "," + sc.b + ") copy=(" + sc2.a + "," + sc2.b + ") same=" + (sc == sc2));

        // Non-Cloneable throws CloneNotSupportedException
        try {
            new NotCloneable().tryClone();
        } catch (CloneNotSupportedException e) {
            System.out.println("notCloneable: " + e.getClass().getSimpleName());
        }
    }
}
