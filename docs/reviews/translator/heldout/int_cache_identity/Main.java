package cases.int_cache_identity;

public class Main {
    static Integer boxI(int x) { return x; }
    static Long boxL(long x) { return x; }
    static Short boxS(short x) { return x; }
    static Byte boxB(byte x) { return x; }
    static Character boxC(char x) { return x; }

    public static void main(String[] args) {
        int[] ivs = {-129, -128, -1, 0, 1, 127, 128, 1000};
        for (int v : ivs) {
            Integer a = Integer.valueOf(v);
            Integer b = boxI(v);
            System.out.println("Integer " + v + ": == " + (a == b) + " != " + (a != b) + " eq " + a.equals(b) + " prim== " + (a == v));
        }

        long[] lvs = {-129L, -128L, 0L, 127L, 128L};
        for (long v : lvs) {
            Long a = Long.valueOf(v);
            Long b = boxL(v);
            System.out.println("Long " + v + ": == " + (a == b) + " eq " + a.equals(b));
        }

        short[] svs = {-129, -128, 0, 127, 128};
        for (short v : svs) {
            Short a = Short.valueOf(v);
            Short b = boxS(v);
            System.out.println("Short " + v + ": == " + (a == b));
        }

        for (byte v : new byte[]{-128, 0, 127}) {
            Byte a = Byte.valueOf(v);
            Byte b = boxB(v);
            System.out.println("Byte " + v + ": == " + (a == b));
        }

        char[] cvs = {0, 65, 127, 128, 1000};
        for (char v : cvs) {
            Character a = Character.valueOf(v);
            Character b = boxC(v);
            System.out.println("Character " + (int) v + ": == " + (a == b));
        }

        Boolean bt1 = Boolean.valueOf(true), bt2 = Boolean.TRUE;
        Boolean bf1 = Boolean.valueOf(false), bf2 = Boolean.FALSE;
        System.out.println("Boolean: " + (bt1 == bt2) + " " + (bf1 == bf2) + " " + (bt1 == bf1));

        // Object reference comparison on cached vs uncached Integer
        Object oi1 = Integer.valueOf(127), oi2 = Integer.valueOf(127);
        Object oi3 = Integer.valueOf(128), oi4 = Integer.valueOf(128);
        System.out.println("Obj Integer 127==: " + (oi1 == oi2) + " 128==: " + (oi3 == oi4));
    }
}
