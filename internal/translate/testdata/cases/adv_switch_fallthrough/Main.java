package cases.adv_switch_fallthrough;

// Classic switch: fall-through, default in the middle, string switch with
// hash collisions, char and byte selectors, yield in a block.
public class Main {
    static String classic(int x) {
        StringBuilder b = new StringBuilder();
        switch (x) {
            case 1: b.append("one ");
            default: b.append("def ");
            case 2: b.append("two "); break;
            case 3: b.append("three ");
        }
        return b.toString();
    }

    static int strs(String s) {
        switch (s) {
            case "Aa": return 1;
            case "BB": return 2;
            case "AaAa": return 3;
            case "BBBB": return 4;
            default: return 0;
        }
    }

    public static void main(String[] args) {
        for (int i = 0; i < 5; i++) System.out.print(classic(i) + "|");
        System.out.println();
        System.out.println(strs("Aa") + " " + strs("BB") + " " + strs("AaBB") + " " + strs("BBBB") + " " + ("Aa".hashCode() == "BB".hashCode()));
        char c = 'b';
        int r = switch (c) { case 'a' -> 1; case 'b' -> { int t = 40; yield t + 2; } default -> -1; };
        byte by = -1;
        switch (by) { case -1 -> System.out.println("minus " + r); default -> System.out.println("other"); }
    }
}
