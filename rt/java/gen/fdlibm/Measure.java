// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.util.Random;
import java.util.function.DoubleBinaryOperator;
import java.util.function.DoubleUnaryOperator;

/**
 * Measures, on the JDK it runs on, whether java.lang.Math's
 * transcendental functions give the bits of StrictMath's (fdlibm's)
 * for many inputs of each function, and how far apart they are in
 * units in the last place when they differ.
 *
 *   $JAVA_HOME/bin/java rt/java/gen/fdlibm/Measure.java
 */
public class Measure {
    static final Random rnd = new Random(20261210L);

    static double ulpDiff(double a, double b) {
        if (Double.doubleToLongBits(a) == Double.doubleToLongBits(b)) return 0;
        if (Double.isNaN(a) || Double.isNaN(b)) return Double.POSITIVE_INFINITY;
        return Math.abs((double) (Double.doubleToLongBits(a) - Double.doubleToLongBits(b)));
    }

    static void unary(String name, DoubleUnaryOperator m, DoubleUnaryOperator s, double lo, double hi, int n) {
        int diff = 0;
        double worst = 0;
        double ex = Double.NaN;
        for (int i = 0; i < n; i++) {
            double x;
            switch (i % 4) {
                case 0 -> x = lo + (hi - lo) * rnd.nextDouble();
                case 1 -> x = (lo + (hi - lo) * rnd.nextDouble()) * rnd.nextDouble();
                case 2 -> x = Math.round((lo + (hi - lo) * rnd.nextDouble()) * 100) / 100.0;
                default -> x = Double.longBitsToDouble(Double.doubleToLongBits(lo + (hi - lo) * rnd.nextDouble()) + rnd.nextInt(5));
            }
            double a = m.applyAsDouble(x), b = s.applyAsDouble(x);
            double d = ulpDiff(a, b);
            if (d != 0) {
                diff++;
                if (d > worst) { worst = d; ex = x; }
            }
        }
        System.out.printf("%-8s %6d of %d differ, worst %.0f ulp%s%n", name, diff, n, worst, diff > 0 ? " at x=" + ex : "");
    }

    static void binary(String name, DoubleBinaryOperator m, DoubleBinaryOperator s, double lo, double hi, double lo2, double hi2, int n) {
        int diff = 0;
        double worst = 0;
        String ex = "";
        for (int i = 0; i < n; i++) {
            double x = lo + (hi - lo) * rnd.nextDouble();
            double y = lo2 + (hi2 - lo2) * rnd.nextDouble();
            if (i % 3 == 0) { x = Math.round(x * 100) / 100.0; y = Math.round(y * 10) / 10.0; }
            double a = m.applyAsDouble(x, y), b = s.applyAsDouble(x, y);
            double d = ulpDiff(a, b);
            if (d != 0) {
                diff++;
                if (d > worst) { worst = d; ex = x + "," + y; }
            }
        }
        System.out.printf("%-8s %6d of %d differ, worst %.0f ulp%s%n", name, diff, n, worst, diff > 0 ? " at " + ex : "");
    }

    public static void main(String[] args) {
        int n = 200000;
        unary("sin", Math::sin, StrictMath::sin, -100, 100, n);
        unary("sin big", Math::sin, StrictMath::sin, -1e9, 1e9, n);
        unary("cos", Math::cos, StrictMath::cos, -100, 100, n);
        unary("tan", Math::tan, StrictMath::tan, -100, 100, n);
        unary("asin", Math::asin, StrictMath::asin, -1, 1, n);
        unary("acos", Math::acos, StrictMath::acos, -1, 1, n);
        unary("atan", Math::atan, StrictMath::atan, -100, 100, n);
        unary("exp", Math::exp, StrictMath::exp, -50, 50, n);
        unary("exp wide", Math::exp, StrictMath::exp, -740, 710, n);
        unary("log", Math::log, StrictMath::log, 1e-10, 1e10, n);
        unary("log10", Math::log10, StrictMath::log10, 1e-10, 1e10, n);
        unary("cbrt", Math::cbrt, StrictMath::cbrt, -1e6, 1e6, n);
        unary("sinh", Math::sinh, StrictMath::sinh, -20, 20, n);
        unary("cosh", Math::cosh, StrictMath::cosh, -20, 20, n);
        unary("tanh", Math::tanh, StrictMath::tanh, -20, 20, n);
        unary("expm1", Math::expm1, StrictMath::expm1, -20, 20, n);
        unary("log1p", Math::log1p, StrictMath::log1p, -0.99, 100, n);
        binary("pow", Math::pow, StrictMath::pow, 0.01, 100, -20, 20, n);
        binary("pow int", Math::pow, StrictMath::pow, 0.5, 2.0, -10, 10, n);
        binary("atan2", Math::atan2, StrictMath::atan2, -100, 100, -100, 100, n);
        binary("hypot", Math::hypot, StrictMath::hypot, -100, 100, -100, 100, n);
    }
}
