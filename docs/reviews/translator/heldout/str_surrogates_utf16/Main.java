package cases.str_surrogates_utf16;

public class Main {
    public static void main(String[] args) {
        String s = "a\uD83D\uDE00b\uD834\uDD1Ec"; // a + 😀 + b + 𝄞 + c
        System.out.println("len=" + s.length() + " cpCount=" + s.codePointCount(0, s.length()));
        for (int i = 0; i < s.length(); i++) {
            System.out.println("i=" + i
                + " char=" + Integer.toHexString(s.charAt(i))
                + " cpAt=" + Integer.toHexString(s.codePointAt(i)));
        }
        for (int i = 1; i <= s.length(); i++) {
            System.out.println("cpBefore(" + i + ")=" + Integer.toHexString(s.codePointBefore(i)));
        }
        System.out.println("sub(1,3)=" + s.substring(1, 3) + " len=" + s.substring(1, 3).length());
        // Split a surrogate pair!
        String halfHi = s.substring(1, 2);
        String halfLo = s.substring(2, 3);
        System.out.println("halfHi len=" + halfHi.length() + " ch=" + Integer.toHexString(halfHi.charAt(0)) + " cp=" + Integer.toHexString(halfHi.codePointAt(0)));
        System.out.println("halfLo len=" + halfLo.length() + " ch=" + Integer.toHexString(halfLo.charAt(0)) + " cp=" + Integer.toHexString(halfLo.codePointAt(0)));
        // Rejoining split surrogates!
        String rejoined = halfHi + halfLo;
        System.out.println("rejoined eq=" + rejoined.equals("\uD83D\uDE00") + " cpAt0=" + Integer.toHexString(rejoined.codePointAt(0)));

        System.out.println("offset(0,2)=" + s.offsetByCodePoints(0, 2) + " offset(7,-2)=" + s.offsetByCodePoints(7, -2));
        System.out.println("idx(😀)=" + s.indexOf(0x1F600) + " idx(𝄞)=" + s.indexOf(0x1D11E) + " lastIdx(😀)=" + s.lastIndexOf(0x1F600));
        char[] arr = s.toCharArray();
        StringBuilder hex = new StringBuilder();
        for (char c : arr) {
            if (hex.length() > 0) hex.append(',');
            hex.append(Integer.toHexString(c));
        }
        System.out.println("chars=" + hex);
    }
}
