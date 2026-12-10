package cases.adv_string_ops;

// String content operations a translation could get wrong: concatenation
// of char, null and arrays-as-objects; compound += on a String through an
// array; repeat and strip around unusual whitespace; equality by content.
public class Main {
    public static void main(String[] args) {
        String s = null;
        s += 'x';
        s += 1 + 2;
        s = 1 + 2 + s + 1 + 2;
        System.out.println(s);
        char c = 'a';
        System.out.println(c + 1);
        System.out.println("" + c + 1);
        System.out.println((char) (c + 1));
        String[] arr = {"p"};
        arr[0] += arr[0] += "q";
        System.out.println(arr[0]);
        String t = "ab";
        String u = new String("ab");
        System.out.println(t.equals(u) + " " + t.hashCode() + " " + u.hashCode() + " " + "ab".compareTo("abc"));
        System.out.println("  x  ".strip() + "|" + "  x  ".trim() + "|");
        System.out.println("ab".repeat(3) + " " + String.join("-", "a", "b", "c"));
        StringBuilder sb = new StringBuilder("hello");
        sb.insert(0, "1.5").append((Object) null).reverse();
        System.out.println(sb);
    }
}
