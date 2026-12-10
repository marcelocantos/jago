package cases.adv_lambda_capture_eval;

import java.util.ArrayList;
import java.util.List;
import java.util.function.Function;
import java.util.function.Supplier;

// Method references evaluate their receiver when created (a null receiver
// throws then), lambdas when called; a lambda capturing a loop variable
// sees each iteration's copy; this captured by a lambda in a constructor.
public class Main {
    String name;
    Supplier<String> greet;
    Main(String n) { greet = () -> "hi " + name; name = n; }
    static int made;
    static Main make(String n) { made++; return n == null ? null : new Main(n); }

    public static void main(String[] args) {
        Supplier<String> ref = make("a")::toString;
        Supplier<String> lam = () -> make("b").name;
        System.out.println(made);
        lam.get(); lam.get();
        System.out.println(made + " " + new Main("c").greet.get());
        try { Supplier<String> bad = make(null)::toString; System.out.println("created"); } catch (NullPointerException e) { System.out.println("NPE at creation"); }
        List<Supplier<Integer>> fs = new ArrayList<>();
        for (int i = 0; i < 3; i++) { int j = i; fs.add(() -> j * 10); }
        for (Supplier<Integer> f : fs) System.out.print(f.get() + " ");
        System.out.println();
        Function<Integer, Function<Integer, Integer>> add = x -> y -> x + y;
        System.out.println(add.apply(3).apply(4) + " " + add.andThen(f -> f.apply(1)).apply(9));
    }
}
