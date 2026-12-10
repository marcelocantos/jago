package cases.r2_diag_twenty;

import java.nio.file.NoSuchFileException;

/**
 * Twenty constructs the README says are diagnosed. main calls none of them.
 * Each method is one site; the diagnostic must name this file and that line.
 */
public class Main {
    record Rec(int x) {}

    public static void main(String[] args) {
        System.out.println("host");
    }

    static boolean dEq(String a, String b) { return a == b; }

    static void dCov() {
        String[] s = {"a"};
        Object[] o = s;
        o[0] = "b";
    }

    static void dZone() { java.time.ZoneId.of("Europe/Paris"); }

    static String dPat(Object o) {
        return switch (o) {
            case Rec(int x) -> "d" + x;
            default -> "n";
        };
    }

    static native int nat(int x);

    static void dRandom() { new java.util.Random().nextInt(); }

    static void dReflect() { Main.class.getDeclaredMethods(); }

    static void dNio() { java.nio.file.Path p = java.nio.file.Path.of("a"); }

    static void dScan() { new java.util.Scanner("a"); }

    static void dBit() { new java.util.BitSet(); }

    static void dDec() { new java.text.DecimalFormat("#"); }

    static void dPri() { new java.util.PriorityQueue<String>(); }

    static void dPar() { java.util.stream.Stream.of(1).parallel(); }

    static void dSec() { new java.security.SecureRandom(); }

    static void dPhaser() { new java.util.concurrent.Phaser(1); }

    static void dSched() { java.util.concurrent.Executors.newSingleThreadScheduledExecutor(); }

    static void dSync() { java.util.Collections.synchronizedList(java.util.List.of("a")); }

    static void dChecked() { java.util.Collections.checkedList(new java.util.ArrayList<String>(), String.class); }

    static void dFile() { new java.io.File("a"); }

    static java.lang.Readable dLam() { return cb -> 0; }

    static void dCatch() {
        try {
            throw new NoSuchFileException("a");
        } catch (NoSuchFileException e) {
            System.out.print(e);
        }
    }
}
