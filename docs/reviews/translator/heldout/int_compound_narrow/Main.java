package cases.int_compound_narrow;

public class Main {
    public static void main(String[] args) {
        // Basic overflow in every operator
        int imax = Integer.MAX_VALUE;
        int imin = Integer.MIN_VALUE;
        System.out.println("i+: " + (imax + 1) + " " + (imin - 1));
        System.out.println("i*: " + (imax * 2) + " " + (imin * -1) + " " + (100000 * 100000));
        System.out.println("i-: " + (-imin) + " " + (-imax));
        long lmax = Long.MAX_VALUE;
        long lmin = Long.MIN_VALUE;
        System.out.println("l+: " + (lmax + 1L) + " " + (lmin - 1L));
        System.out.println("l*: " + (lmax * 2L) + " " + (lmin * -1L));
        System.out.println("l-: " + (-lmin));

        // Compound assignments with implicit narrowing
        byte b = 127;
        b += 1;
        System.out.println("b+=1: " + b);
        b -= 200;
        System.out.println("b-=200: " + b);
        b *= 3;
        System.out.println("b*=3: " + b);
        b = -128;
        b /= -1;
        System.out.println("b/=-1: " + b);
        b = -1;
        b >>>= 1; // (-1 >>> 1) = 0x7fffffff -> (byte) -1!
        System.out.println("b>>>=1: " + b);
        b = -1;
        b >>>= 24; // 0x000000ff -> (byte) -1!
        System.out.println("b>>>=24: " + b);
        b = -1;
        b >>>= 25; // 0x0000007f -> (byte) 127!
        System.out.println("b>>>=25: " + b);
        b = 1;
        b |= 0x102;
        System.out.println("b|=0x102: " + b);

        short s = -1;
        s >>>= 1; // 0x7fffffff -> (short) -1
        System.out.println("s>>>=1: " + s);
        s = -1;
        s >>>= 17; // 0x00007fff -> (short) 32767
        System.out.println("s>>>=17: " + s);
        s = Short.MIN_VALUE;
        s /= -1;
        System.out.println("s/=-1: " + s);
        s = 30000;
        s += 10000;
        System.out.println("s+=10000: " + s);

        char c = 40000;
        c *= 2;
        System.out.println("c*=2: " + (int) c);
        c = 0;
        c -= 1;
        System.out.println("c-=1: " + (int) c);
        c = 65535;
        c += 1;
        System.out.println("c+=1: " + (int) c);
        c = 65535;
        c += 1.9;
        System.out.println("c+=1.9: " + (int) c);

        // Compound assignment with double rhs into int/byte
        int iv = 10;
        iv += 2.7;
        System.out.println("iv+=2.7: " + iv);
        iv = 10;
        iv += Double.POSITIVE_INFINITY;
        System.out.println("iv+=Inf: " + iv);
        byte bb = 1;
        bb += 1e20; // (byte)(int)(1.0 + 1e20) = (byte)Integer.MAX_VALUE = -1
        System.out.println("bb+=1e20: " + bb);

        // Post/pre inc/dec wrapping on byte/short/char
        byte b2 = 127;
        byte b2prev = b2++;
        System.out.println("b2++: prev=" + b2prev + " now=" + b2);
        short s2 = -32768;
        short s2now = --s2;
        System.out.println("--s2: " + s2now);
        char c2 = 0;
        char c2now = --c2;
        System.out.println("--c2: " + (int) c2now);
    }
}
