package cases.math_ulps_reviewer;

public class Main {
    public static void main(String[] args) {
        // Test Math.pow (whole & fractional), exp, log, log10, sin, cos (StrictMath), tan, cbrt, atan2, hypot
        double[][] pows = {
            {1.0001, 10000}, {1.05, 30}, {1.07, 10}, {1.005, 360},
            {2.0, 0.5}, {3.0, 0.3}, {1.05, 2.5}, {10.0, -3.5},
            {0.9999, 10000}, {Math.E, 2.5}, {1.23456, 7.89}, {0.5, 0.3333333333333333}
        };
        for (int i = 0; i < pows.length; i++) {
            System.out.println("pow[" + i + "]=" + Math.pow(pows[i][0], pows[i][1]));
        }

        double[] xs = {0.1, 0.5, 1.0, 1.5, 2.0, 3.0, 10.0, -1.0, 0.123456789, 100.0};
        for (int i = 0; i < xs.length; i++) {
            double x = xs[i];
            System.out.println("exp[" + i + "]=" + Math.exp(x));
            if (x > 0) {
                System.out.println("log[" + i + "]=" + Math.log(x));
                System.out.println("log10[" + i + "]=" + Math.log10(x));
            }
            // Math.sin and Math.cos are intrinsics that can differ from
            // StrictMath's (fdlibm's) bits by one ulp (README, known
            // differences); the case compares StrictMath's and bounds
            // Math's.
            System.out.println("sin[" + i + "]=" + StrictMath.sin(x) + " " + (Math.abs(Math.sin(x) - StrictMath.sin(x)) <= Math.ulp(StrictMath.sin(x))));
            System.out.println("cos[" + i + "]=" + StrictMath.cos(x) + " " + (Math.abs(Math.cos(x) - StrictMath.cos(x)) <= Math.ulp(StrictMath.cos(x))));
            System.out.println("tan[" + i + "]=" + Math.tan(x));
            System.out.println("cbrt[" + i + "]=" + Math.cbrt(x));
        }
        System.out.println("atan2=" + Math.atan2(1.0, 3.0) + " " + Math.atan2(-2.5, 1.7));
        System.out.println("hypot=" + Math.hypot(3.0, 4.0) + " " + Math.hypot(1.5, 2.7));
    }
}
