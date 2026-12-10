package cases.exc_catch_hierarchy;

import java.util.*;

public class Main {
    static class Box { int f; }

    static void check(String label, Runnable r) {
        try {
            r.run();
            System.out.println(label + ": NO THROW");
        } catch (RuntimeException e) {
            System.out.println(label + " [RE] " + e.getClass().getSimpleName() + ": " + e.getMessage());
        } catch (Exception e) {
            System.out.println(label + " [EX] " + e.getClass().getSimpleName() + ": " + e.getMessage());
        } catch (Error e) {
            System.out.println(label + " [ER] " + e.getClass().getSimpleName() + ": " + e.getMessage());
        } catch (Throwable t) {
            System.out.println(label + " [TH] " + t.getClass().getSimpleName() + ": " + t.getMessage());
        }
    }

    public static void main(String[] args) {
        // Helpful NPEs (JEP 358)
        check("npe-field-read", () -> { Box b = null; int x = b.f; System.out.println(x); });
        check("npe-field-write", () -> { Box b = null; b.f = 1; });
        check("npe-call", () -> { String s = null; s.length(); });
        check("npe-arr-load", () -> { int[] a = null; int x = a[0]; System.out.println(x); });
        check("npe-arr-store", () -> { int[] a = null; a[0] = 1; });
        check("npe-arr-len", () -> { String[] a = null; int x = a.length; System.out.println(x); });
        check("npe-unbox", () -> { Integer i = null; int x = i + 1; System.out.println(x); });
        check("npe-throw-null", () -> { RuntimeException e = null; throw e; });
        check("npe-sync-null", () -> { Object o = null; synchronized (o) {} });

        // Other JVM-raised runtime exceptions
        check("arith", () -> { int d = 0; int x = 1 / d; System.out.println(x); });
        check("aioobe", () -> { int[] a = new int[2]; int x = a[5]; System.out.println(x); });
        check("aioobe-neg", () -> { int[] a = new int[2]; int x = a[-1]; System.out.println(x); });
        check("neg-arr", () -> { int n = -3; int[] a = new int[n]; System.out.println(a.length); });
        check("nfe", () -> Integer.parseInt("xyz"));
        check("cce", () -> { Object o = "hello"; Integer x = (Integer) o; System.out.println(x); });
        check("cme-list", () -> {
            List<String> l = new ArrayList<>(Arrays.asList("a", "b", "c"));
            for (String s : l) {
                if (s.equals("b")) l.add("d");
            }
        });
        check("cme-map", () -> {
            Map<String, Integer> m = new HashMap<>();
            m.put("a", 1); m.put("b", 2);
            for (String k : m.keySet()) {
                m.put("c", 3);
            }
        });
        check("uoe-listof", () -> List.of("a").add("b"));
        check("uoe-unmod", () -> Collections.unmodifiableList(new ArrayList<>()).add("a"));
        check("nsee-opt", () -> Optional.empty().get());
        check("nsee-iter", () -> Collections.emptyList().iterator().next());
        check("error-catch", () -> { throw new AssertionError("boom"); });
    }
}
