package cases.str_builder_surrogates;

public class Main {
    public static void main(String[] args) {
        StringBuilder sb = new StringBuilder("a\uD83D\uDE00b\uD834\uDD1Ec");
        System.out.println("init: " + sb + " len=" + sb.length());

        // reverse MUST keep valid surrogate pairs intact!
        sb.reverse();
        System.out.println("rev: " + sb + " len=" + sb.length()
            + " cp1=" + Integer.toHexString(sb.codePointAt(1))
            + " cp4=" + Integer.toHexString(sb.codePointAt(4)));

        sb.reverse();
        System.out.println("rev2: " + sb);

        // insert, delete, deleteCharAt, replace, setCharAt, appendCodePoint
        sb.insert(3, "XY");
        System.out.println("after insert: " + sb);
        sb.delete(1, 3); // removes emoji
        System.out.println("after delete: " + sb);
        sb.deleteCharAt(0);
        System.out.println("after deleteCharAt: " + sb);
        sb.replace(0, 2, "Z");
        System.out.println("after replace: " + sb);
        sb.setCharAt(0, 'Q');
        System.out.println("after setCharAt: " + sb);
        sb.appendCodePoint(0x1F680); // rocket
        System.out.println("after appendCP: " + sb + " len=" + sb.length());
        System.out.println("sub: " + sb.substring(1, 4) + " idxOf: " + sb.indexOf("\uD834\uDD1E"));
    }
}
