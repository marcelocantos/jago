// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.io.PrintWriter;
import java.util.Random;
import java.util.function.DoubleBinaryOperator;
import java.util.function.DoubleUnaryOperator;

/**
 * Writes, for each StrictMath function the runtime ports from fdlibm,
 * inputs and the bits StrictMath returns for them, to
 * testdata/fdlibm/<name>.txt: one line per case, the input bits (and the
 * second input's) and the result bits, in hexadecimal. The Go test
 * TestFdlibmAgainstJDK compares the port with them.
 *
 *   $JAVA_HOME/bin/java rt/java/gen/fdlibm/Gen.java rt/java
 */
public class Gen {
    static final Random rnd = new Random(20261210L);
    static final double[] SPECIAL = {0.0, -0.0, 1.0, -1.0, 0.5, -0.5, 2.0, -2.0, 3.0, 10.0, 100.0, 1e-300, -1e-300, 1e300, -1e300,
            Double.MIN_VALUE, -Double.MIN_VALUE, Double.MAX_VALUE, -Double.MAX_VALUE, Double.MIN_NORMAL, -Double.MIN_NORMAL,
            Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, Math.PI, -Math.PI, Math.PI / 2, Math.PI / 4,
            Math.E, 709.782712893384, -745.1332191019411, 1e-10, 710, 1e22, 1e-20, 0.1, 0.3, 7.0, 1.0000000000000002, 0.9999999999999999};

    static String hex(double d) { return String.format("%016x", Double.doubleToRawLongBits(d)); }

    static double sample(double lo, double hi, int i) {
        switch (i % 6) {
            case 0: return lo + (hi - lo) * rnd.nextDouble();
            case 1: return (lo + (hi - lo) * rnd.nextDouble()) * rnd.nextDouble();
            case 2: return Math.round((lo + (hi - lo) * rnd.nextDouble()) * 100) / 100.0;
            case 3: return Math.round((lo + (hi - lo) * rnd.nextDouble()) * 10) / 10.0;
            case 4: return Double.longBitsToDouble(Double.doubleToLongBits(lo + (hi - lo) * rnd.nextDouble()) + rnd.nextInt(9) - 4);
            default: return Math.scalb(rnd.nextDouble() * 2 - 1, rnd.nextInt(60) - 40);
        }
    }

    static void unary(String root, String name, DoubleUnaryOperator f, double lo, double hi, int n) throws Exception {
        try (PrintWriter w = new PrintWriter(root + "/testdata/fdlibm/" + name + ".txt")) {
            for (double x : SPECIAL) w.println(hex(x) + " " + hex(f.applyAsDouble(x)));
            for (int i = 0; i < n; i++) {
                double x = sample(lo, hi, i);
                w.println(hex(x) + " " + hex(f.applyAsDouble(x)));
            }
        }
    }

    static void binary(String root, String name, DoubleBinaryOperator f, double lo, double hi, double lo2, double hi2, int n) throws Exception {
        try (PrintWriter w = new PrintWriter(root + "/testdata/fdlibm/" + name + ".txt")) {
            for (double x : SPECIAL) {
                for (double y : new double[]{0.0, -0.0, 1.0, -1.0, 0.5, 2.0, -2.0, 3.0, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, 1e300, 1e-300, 0.1, 1024, -1075, 1e10, 0.3333333333333333}) {
                    w.println(hex(x) + " " + hex(y) + " " + hex(f.applyAsDouble(x, y)));
                }
            }
            for (int i = 0; i < n; i++) {
                double x = sample(lo, hi, i), y = sample(lo2, hi2, i / 2 + 1);
                w.println(hex(x) + " " + hex(y) + " " + hex(f.applyAsDouble(x, y)));
            }
        }
    }

    public static void main(String[] a) throws Exception {
        String root = a.length > 0 ? a[0] : "rt/java";
        int n = 1500;
        unary(root, "sin", StrictMath::sin, -50, 50, n);
        unary(root, "sinbig", StrictMath::sin, -1e10, 1e10, n);
        unary(root, "cos", StrictMath::cos, -50, 50, n);
        unary(root, "tan", StrictMath::tan, -50, 50, n);
        unary(root, "asin", StrictMath::asin, -1, 1, n);
        unary(root, "acos", StrictMath::acos, -1, 1, n);
        unary(root, "atan", StrictMath::atan, -100, 100, n);
        unary(root, "exp", StrictMath::exp, -50, 50, n);
        unary(root, "expwide", StrictMath::exp, -750, 720, n);
        unary(root, "log", StrictMath::log, 1e-10, 1e10, n);
        unary(root, "log10", StrictMath::log10, 1e-10, 1e10, n);
        unary(root, "cbrt", StrictMath::cbrt, -1e6, 1e6, n);
        unary(root, "sinh", StrictMath::sinh, -30, 30, n);
        unary(root, "cosh", StrictMath::cosh, -30, 30, n);
        unary(root, "tanh", StrictMath::tanh, -30, 30, n);
        unary(root, "expm1", StrictMath::expm1, -30, 30, n);
        unary(root, "log1p", StrictMath::log1p, -0.99, 100, n);
        binary(root, "pow", StrictMath::pow, 0.01, 100, -20, 20, n);
        binary(root, "powwide", StrictMath::pow, -5, 5, -1100, 1100, n);
        binary(root, "atan2", StrictMath::atan2, -100, 100, -100, 100, n);
        binary(root, "hypot", StrictMath::hypot, -1e5, 1e5, -1e5, 1e5, n);
    }
}
