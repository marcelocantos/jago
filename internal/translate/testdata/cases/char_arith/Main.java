package cases.char_arith;

public class Main {
    public static void main(String[] args) {
        char c = 'A';
        int i = c + 1;
        char d = (char) i;
        c += 2;
        c++;
        System.out.println(c + " " + d + " " + i + " " + (int) c + " " + (c > d) + " " + (char) (c - 'A' + 'a'));
        char max = Character.MAX_VALUE;
        max++;
        char min = 0;
        min--;
        System.out.println((int) max + " " + (int) min + " " + (max < min));
        System.out.println('a' + 'b' + " " + (char) ('a' + 'b') + " " + "" + 'a' + 'b' + " " + ('a' + "b"));
        System.out.println(Character.isDigit('5') + " " + Character.isLetter('_') + " " + Character.isLetterOrDigit('z') + " " + Character.isWhitespace('\t') + " " + Character.isUpperCase('Q') + " " + Character.toLowerCase('Q') + " " + Character.toUpperCase('ß') + " " + Character.getNumericValue('a') + " " + Character.digit('f', 16) + " " + Character.forDigit(11, 16));
        int sum = 0;
        for (char ch = 'a'; ch <= 'e'; ch++) {
            sum += ch;
        }
        System.out.println(sum);
        StringBuilder sb = new StringBuilder();
        for (char ch : "Hello, World".toCharArray()) {
            if (Character.isLetter(ch)) {
                sb.append(Character.isUpperCase(ch) ? Character.toLowerCase(ch) : Character.toUpperCase(ch));
            } else {
                sb.append((int) ch).append(';');
            }
        }
        System.out.println(sb);
        char[] digits = new char[5];
        for (int k = 0; k < digits.length; k++) {
            digits[k] = (char) ('0' + k * 2);
        }
        System.out.println(new String(digits) + " " + String.valueOf(digits, 1, 3) + " " + digits.length + " " + (digits[4] - '0'));
        byte b = (byte) 'é';
        short s = (short) '￿';
        long l = 'x';
        float f = 'x';
        double db = 'x' / 7;
        System.out.println(b + " " + s + " " + l + " " + f + " " + db + " " + (char) 955 + " " + (int) 'λ' + " " + ('x' == 120) + " " + (c == 'D'));
        Character boxed = 'z';
        char unboxed = boxed;
        int promoted = boxed + 1;
        System.out.println(boxed + " " + unboxed + " " + promoted + " " + boxed.compareTo('a') + " " + boxed.equals('z') + " " + Character.valueOf('z').hashCode() + " " + Character.toString(97) + " " + Character.compare('a', 'c'));
        switch (c) {
            case 'D' -> System.out.println("is D");
            default -> System.out.println("not D");
        }
        System.out.println("A\t|\\|\"|\'|\101|" + '\'' + '"' + '\n' + "end");
    }
}
