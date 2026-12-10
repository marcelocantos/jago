package cases.bi_arithmetic_edge;

import java.math.BigInteger;
import java.util.Arrays;

public class Main {
    public static void main(String[] args) {
        // >128-bit and >512-bit arithmetic
        BigInteger a = new BigInteger("12345678901234567890123456789012345678901234567890");
        BigInteger b = new BigInteger("9876543210987654321098765432109876543210");
        System.out.println("add=" + a.add(b));
        System.out.println("sub=" + b.subtract(a));
        System.out.println("mul=" + a.multiply(b));
        BigInteger[] dr = a.divideAndRemainder(b);
        System.out.println("div=" + dr[0] + " rem=" + dr[1]);
        System.out.println("pow10=" + BigInteger.valueOf(17).pow(60));

        // mod vs remainder on negative numbers!
        BigInteger neg = BigInteger.valueOf(-7);
        BigInteger m = BigInteger.valueOf(3);
        System.out.println("-7 mod 3=" + neg.mod(m) + " -7 rem 3=" + neg.remainder(m));
        System.out.println("-7 rem -3=" + neg.remainder(BigInteger.valueOf(-3)));
        try {
            neg.mod(BigInteger.valueOf(-3));
        } catch (ArithmeticException e) {
            System.out.println("mod neg: " + e.getClass().getSimpleName() + ": " + e.getMessage());
        }

        // gcd, modInverse, modPow
        System.out.println("gcd=" + BigInteger.valueOf(-48).gcd(BigInteger.valueOf(18)));
        System.out.println("modInv=" + BigInteger.valueOf(17).modInverse(BigInteger.valueOf(3120)));
        System.out.println("modPow=" + BigInteger.valueOf(7).modPow(BigInteger.valueOf(100), BigInteger.valueOf(1000000007)));
        System.out.println("modPowNegExp=" + BigInteger.valueOf(17).modPow(BigInteger.valueOf(-1), BigInteger.valueOf(3120)));

        // shiftRight on negative BigInteger (floor division by 2^n!)
        for (int v : new int[]{-1, -2, -3, -7, -8, 7}) {
            BigInteger bi = BigInteger.valueOf(v);
            System.out.println("v=" + v
                + " >>1=" + bi.shiftRight(1)
                + " >>2=" + bi.shiftRight(2)
                + " <<2=" + bi.shiftLeft(2)
                + " bitLen=" + bi.bitLength()
                + " bitCnt=" + bi.bitCount()
                + " not=" + bi.not()
                + " bytes=" + Arrays.toString(bi.toByteArray()));
        }

        // Bitwise on negatives (two's complement semantics!)
        BigInteger x = BigInteger.valueOf(-5);
        BigInteger y = BigInteger.valueOf(3);
        System.out.println("bit: and=" + x.and(y) + " or=" + x.or(y) + " xor=" + x.xor(y)
            + " testBit0=" + x.testBit(0) + " testBit1=" + x.testBit(1) + " testBit100=" + x.testBit(100)
            + " setBit2=" + x.setBit(2));

        // Radix and signum/magnitude ctor
        System.out.println("radix16=" + a.toString(16) + " radix36=" + a.negate().toString(36));
        BigInteger fromMag = new BigInteger(-1, new byte[]{1, 0});
        System.out.println("fromMag=" + fromMag);
    }
}
