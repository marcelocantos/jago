package cases.math_api;

public class Main {
    public static void main(String[] args) {
        System.out.println(Math.abs(-5) + " " + Math.abs(-5L) + " " + Math.abs(-2.5) + " " + Math.abs(-0.0) + " " + Math.abs(Integer.MIN_VALUE) + " " + Math.abs(Long.MIN_VALUE) + " " + Math.abs(-1.5f) + " " + Math.max(3, 7) + Math.min(3, 7) + " " + Math.max(3L, 7) + " " + Math.max(1.5, 2) + " " + Math.min(-0.0, 0.0) + " " + Math.max(-0.0, 0.0) + " " + Math.max(Double.NaN, 1) + " " + Math.min(1f, Float.NaN) + " " + Math.max(Integer.MIN_VALUE, -1) + " " + Math.signum(-2.5) + Math.signum(0.0) + Math.signum(3f) + " " + Math.negateExact(5) + " " + Math.absExact(-5));
        System.out.println(Math.floor(2.7) + " " + Math.floor(-2.7) + " " + Math.ceil(2.1) + " " + Math.ceil(-2.1) + " " + Math.ceil(-0.5) + " " + Math.rint(2.5) + Math.rint(3.5) + Math.rint(-2.5) + " " + Math.round(2.5) + Math.round(-2.5) + Math.round(2.4) + Math.round(-2.6) + " " + Math.round(2.5f) + Math.round(-2.5f) + " " + Math.round(0.49999999999999994) + " " + Math.round(Double.NaN) + " " + Math.round(1e19) + " " + Math.round(-1e19) + " " + Math.round(Float.MAX_VALUE) + " " + Math.round(4503599627370497.0) + " " + Math.floor(Double.NaN) + " " + Math.ceil(Double.NEGATIVE_INFINITY));
        System.out.println(Math.sqrt(16) + " " + Math.sqrt(2) + " " + Math.sqrt(-1) + " " + Math.cbrt(27) + " " + Math.pow(2, 10) + " " + Math.pow(2, -1) + " " + Math.pow(-8, 1.0 / 3) + " " + Math.pow(0, 0) + " " + Math.pow(10, 15) + " " + Math.pow(1.0001, 10000) + " " + Math.pow(Double.NaN, 0) + " " + Math.hypot(3, 4) + " " + Math.exp(0) + " " + Math.log(Math.E) + " " + Math.log10(1000) + " " + Math.log(0) + " " + Math.log(-1) + " " + Math.E + " " + Math.PI);
        System.out.println(Math.sin(0) + " " + Math.cos(0) + " " + Math.tan(0) + " " + Math.sin(Math.PI / 2) + " " + Math.cos(Math.PI) + " " + Math.atan(1) * 4 + " " + Math.atan2(1, 1) + " " + Math.asin(1) + " " + Math.acos(1) + " " + Math.toDegrees(Math.PI) + " " + Math.toRadians(180) + " " + Math.sinh(0) + Math.cosh(0) + Math.tanh(0));
        for (String op : new String[] {"addExact", "addExactL", "subtractExact", "multiplyExact", "multiplyExactL", "toIntExact", "incrementExact", "decrementExact", "negateExact", "absExact", "floorDiv0"}) {
            try {
                long r = switch (op) {
                    case "addExact" -> Math.addExact(Integer.MAX_VALUE, 1);
                    case "addExactL" -> Math.addExact(Long.MAX_VALUE, 1L);
                    case "subtractExact" -> Math.subtractExact(Integer.MIN_VALUE, 1);
                    case "multiplyExact" -> Math.multiplyExact(1 << 16, 1 << 16);
                    case "multiplyExactL" -> Math.multiplyExact(1L << 32, 1L << 32);
                    case "toIntExact" -> Math.toIntExact(1L << 31);
                    case "incrementExact" -> Math.incrementExact(Integer.MAX_VALUE);
                    case "decrementExact" -> Math.decrementExact(Long.MIN_VALUE);
                    case "negateExact" -> Math.negateExact(Integer.MIN_VALUE);
                    case "absExact" -> Math.absExact(Integer.MIN_VALUE);
                    default -> Math.floorDiv(1, 0);
                };
                System.out.print(op + "=" + r + " ");
            } catch (ArithmeticException e) {
                System.out.print(op + ":" + e.getMessage() + "; ");
            }
        }
        System.out.println();
        System.out.println(Math.addExact(2, 3) + " " + Math.multiplyExact(46340, 46340) + " " + Math.multiplyExact(3_000_000_000L, 3) + " " + Math.toIntExact(-2147483648L) + " " + Math.floorDiv(7, 2) + Math.floorDiv(-7, 2) + Math.floorMod(-7, 2) + Math.floorMod(7, -2) + " " + Math.multiplyHigh(Long.MAX_VALUE, 4) + " " + Math.fma(2.0, 3.0, 1.0) + " " + Math.ulp(1.0) + " " + Math.nextUp(1.0) + " " + Math.nextDown(1.0f) + " " + Math.scalb(1.5, 4) + " " + Math.getExponent(1024.5) + " " + Math.copySign(3.0, -0.0) + " " + Math.clamp(15, 0, 10) + " " + Math.clamp(-2.5, -1.0, 1.0) + " " + Math.IEEEremainder(10, 3) + " " + StrictMath.sqrt(9) + StrictMath.abs(-1));
        double sum = 0;
        for (int i = 1; i <= 100; i++) {
            sum += 1.0 / (i * i);
        }
        float fsum = 0;
        for (int i = 1; i <= 100; i++) {
            fsum += 1.0f / i;
        }
        double compound = 1000;
        for (int y = 0; y < 30; y++) {
            compound *= 1.07;
        }
        long factorial = 1;
        for (int i = 2; i <= 20; i++) {
            factorial = Math.multiplyExact(factorial, i);
        }
        System.out.println(sum + " " + fsum + " " + compound + " " + Math.round(compound * 100) / 100.0 + " " + factorial + " " + Math.sqrt(sum * 6) + " " + (0.1 + 0.2) + " " + (0.1f + 0.2f) + " " + 1.1 * 3 + " " + 100 * 1.1 + " " + 3 * 0.1 + " " + (float) (3 * 0.1) + " " + 1e16 + 1 + " " + (1e16 + 1) + " " + (long) 1e16 + 1 + " " + 0.1 * 3 / 3 + " " + 2.0 / 3 * 3);
    }
}
