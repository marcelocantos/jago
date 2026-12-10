package cases.r2_erasure_intersection;

/** Intersection bound: CharSequence methods and Comparable on one type variable. */
public class Main {
    static <T extends CharSequence & Comparable<T>> String both(T t) {
        return t.length() + ":" + t.subSequence(0, 1) + ":" + t.compareTo(t);
    }

    public static void main(String[] args) {
        System.out.println(both("ab"));
        System.out.println(both(""));
        StringBuilder sb = new StringBuilder("xy");
        System.out.println(both(sb));
    }
}
