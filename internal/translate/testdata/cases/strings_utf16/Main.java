package cases.strings_utf16;

public class Main {
    public static void main(String[] args) {
        String s = "héllo wörld";
        System.out.println(s.length());
        System.out.println(s.charAt(1));
        System.out.println((int) s.charAt(1));
        System.out.println(s.substring(2, 7));
        System.out.println(s.indexOf("wör"));
        System.out.println(s.indexOf('ö'));
        System.out.println(s.lastIndexOf('l'));
        System.out.println(s.toUpperCase());
        String emoji = "a😀b";
        System.out.println(emoji.length());
        System.out.println((int) emoji.charAt(1));
        System.out.println((int) emoji.charAt(2));
        System.out.println(emoji.codePointAt(1));
        System.out.println(emoji.substring(3));
        System.out.println(emoji.indexOf("b"));
        System.out.println(emoji);
        StringBuilder sb = new StringBuilder(emoji);
        System.out.println(sb.reverse());
        System.out.println(sb.length());
        String n = null;
        System.out.println("value: " + n);
        System.out.println(n + "!");
        System.out.println(n + null);
        String t = "x";
        t += null;
        t += 1;
        t += 'c';
        t += 2.5;
        t += true;
        t += 10L;
        t += 1.5f;
        System.out.println(t);
        System.out.println(1 + 2 + "3" + 4 + 5);
        System.out.println("a" + 'b' + 'c');
        System.out.println('b' + 'c' + "a");
        char c = 'q';
        System.out.println(c + 1);
        System.out.println("" + c + 1);
        System.out.println("abc".compareTo("abd"));
        System.out.println("abc".compareTo("ab"));
        System.out.println("B".compareTo("a"));
        System.out.println("Abc".equalsIgnoreCase("aBC"));
        System.out.println("abc".equals(null));
        System.out.println("  pad ".trim() + "|");
        System.out.println("a,b,,c,,".split(",").length);
        for (String part : "a,b,,c,,".split(",")) {
            System.out.print("[" + part + "]");
        }
        System.out.println();
        for (String part : "a1b22c".split("\\d+")) {
            System.out.print("[" + part + "]");
        }
        System.out.println();
        System.out.println("hello".replace('l', 'L'));
        System.out.println("hello".replace("ll", ""));
        System.out.println("a.b.c".replace(".", "::"));
        System.out.println("hello".contains("ell"));
        System.out.println("hello".startsWith("he") + " " + "hello".endsWith("lo"));
        System.out.println("hello".hashCode());
        System.out.println("héllo wörld".hashCode());
        System.out.println(emoji.hashCode());
        System.out.println("".isEmpty() + " " + " ".isBlank());
        System.out.println(String.join("-", "a", "b", "c"));
        System.out.println("ab".repeat(3));
        System.out.println("Hello".chars().sum());
        char[] arr = "hey".toCharArray();
        arr[0] = 'H';
        System.out.println(new String(arr));
        System.out.println(String.valueOf(arr, 1, 2).length() + String.valueOf(3.0));
        System.out.println("x".equals(t.substring(0, 1)));
        System.out.println("ß".toUpperCase());
        System.out.println("İ".toLowerCase().length());
        try {
            System.out.println("abc".charAt(5));
        } catch (StringIndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        try {
            System.out.println("abc".substring(2, 1));
        } catch (StringIndexOutOfBoundsException e) {
            System.out.println(e.getMessage());
        }
        try {
            System.out.println(n.length());
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
    }
}
