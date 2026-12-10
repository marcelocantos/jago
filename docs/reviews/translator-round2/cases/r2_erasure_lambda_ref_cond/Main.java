package cases.r2_erasure_lambda_ref_cond;

import java.util.ArrayList;
import java.util.List;
import java.util.function.Function;

/** Checkcasts inside a lambda, a method reference, and a conditional. */
public class Main {
    static String up(String s) { return s.toUpperCase(); }

    public static void main(String[] args) {
        List<String> sl = new ArrayList<>();
        sl.add("ab");
        List raw = sl;
        raw.add(Integer.valueOf(3));
        try {
            StringBuilder sb = new StringBuilder();
            sl.forEach(s -> sb.append(s.toUpperCase()).append(';'));
            System.out.println("lam " + sb);
        } catch (Throwable t) {
            System.out.println("lam " + t.getClass().getName());
        }
        try {
            Function<String, String> f = Main::up;
            System.out.println("ref " + sl.stream().map(f).toList());
        } catch (Throwable t) {
            System.out.println("ref " + t.getClass().getName());
        }
        try {
            boolean cond = true;
            String s = cond ? sl.get(1) : "x";
            System.out.println("cond " + s);
        } catch (Throwable t) {
            System.out.println("cond " + t.getClass().getName());
        }
        try {
            String s = false ? sl.get(1) : "safe";
            System.out.println("condf " + s);
        } catch (Throwable t) {
            System.out.println("condf " + t.getClass().getName());
        }
    }
}
