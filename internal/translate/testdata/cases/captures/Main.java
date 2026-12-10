package cases.captures;

import java.util.ArrayList;
import java.util.List;
import java.util.function.Function;
import java.util.function.IntSupplier;
import java.util.function.Supplier;

public class Main {
    int field = 1;
    static int shared = 100;

    List<Supplier<String>> build() {
        List<Supplier<String>> out = new ArrayList<>();
        for (int i = 0; i < 3; i++) {
            int copy = i;
            out.add(() -> "i" + copy + "f" + field);
        }
        for (String name : new String[] {"a", "b"}) {
            out.add(() -> name + shared);
        }
        int n = 0;
        while (n < 2) {
            final int k = n * 10;
            out.add(() -> "k" + k);
            n++;
        }
        return out;
    }

    Function<Integer, Function<Integer, Integer>> curried() {
        return a -> b -> a * b + field;
    }

    static IntSupplier counter() {
        int[] state = {0};
        return () -> ++state[0];
    }

    static Supplier<Supplier<String>> nested(String outer) {
        return () -> {
            String middle = outer + "-m";
            return () -> {
                String inner = middle + "-i";
                return inner + outer.length();
            };
        };
    }

    interface Visitor {
        void visit(int value);
    }

    static void each(int[] values, Visitor v) {
        for (int value : values) {
            v.visit(value);
        }
    }

    public static void main(String[] args) {
        Main m = new Main();
        List<Supplier<String>> suppliers = m.build();
        m.field = 9;
        shared = 200;
        StringBuilder sb = new StringBuilder();
        for (Supplier<String> s : suppliers) {
            sb.append(s.get()).append(' ');
        }
        System.out.println(sb);
        Function<Integer, Integer> triple = m.curried().apply(3);
        m.field = 1;
        IntSupplier c1 = counter(), c2 = counter();
        System.out.println(triple.apply(4) + " " + c1.getAsInt() + c1.getAsInt() + c2.getAsInt() + c1.getAsInt() + " " + nested("out").get().get());
        int[] sum = {0};
        List<Integer> seen = new ArrayList<>();
        StringBuilder trace = new StringBuilder();
        each(new int[] {3, 1, 4, 1, 5}, value -> {
            sum[0] += value;
            seen.add(value * 2);
            trace.append(value);
        });
        Visitor anon = new Visitor() {
            int calls;

            @Override
            public void visit(int value) {
                calls++;
                sum[0] -= value;
                trace.append('/').append(calls);
            }
        };
        each(new int[] {2, 2}, anon);
        Runnable[] tasks = new Runnable[3];
        for (int i = 0; i < tasks.length; i++) {
            int id = i;
            tasks[i] = () -> trace.append("[t").append(id).append(']');
        }
        for (int i = tasks.length - 1; i >= 0; i--) {
            tasks[i].run();
        }
        String effectivelyFinal = "ef";
        Supplier<String> late = () -> effectivelyFinal + sum[0];
        sum[0] = 1000;
        Object lock = new Object();
        Supplier<Boolean> identity = () -> lock.equals(lock) && m == m;
        Supplier<Main> self = () -> m;
        self.get().field = 77;
        System.out.println(sum[0] + " " + seen + " " + trace + " " + late.get() + " " + identity.get() + " " + m.field);
        List<Function<Integer, Integer>> fns = new ArrayList<>();
        for (int i = 1; i <= 3; i++) {
            int factor = i;
            fns.add(x -> x * factor);
            fns.add(x -> x + factor);
        }
        int acc = 1;
        for (Function<Integer, Integer> f : fns) {
            acc = f.apply(acc);
        }
        Function<Integer, Integer> composed = fns.get(0).andThen(fns.get(3)).compose(fns.get(5));
        System.out.println(acc + " " + composed.apply(1) + " " + Function.<Integer>identity().apply(5));
    }
}
