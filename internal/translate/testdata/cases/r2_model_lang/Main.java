package cases.r2_model_lang;

/** Model sample, lang members round 1 did not call. */
public class Main {
    public static void main(String[] args) {
        System.out.println("strip " + "  hi \n".strip());
        System.out.println("repeat " + "ab".repeat(3));
        System.out.println("blank " + " ".isBlank() + " " + "x".isBlank());
        System.out.println("sub " + "abc".substring(1, 3));
        System.out.println("nlz " + Integer.numberOfLeadingZeros(1) + " " + Integer.numberOfLeadingZeros(0));
        System.out.println("bits " + Integer.bitCount(-1) + " " + Long.bitCount(7));
        System.out.println("floor " + Math.floorDiv(-5, 2) + " " + Math.floorDiv(5, -2));
        System.out.println("exact " + Math.addExact(2, 40));
        System.out.println("finite " + Double.isFinite(1.0) + " " + Double.isFinite(Double.NaN) + " " + Double.isFinite(Double.POSITIVE_INFINITY));
        System.out.println("digit " + Character.digit('f', 16) + " " + Character.digit('g', 16));
        System.out.println("sb " + new StringBuilder("ab").insert(1, "X").delete(0, 1));
        Class<?> c = String[].class;
        System.out.println("cls " + c.isArray() + " " + c.getSimpleName() + " " + Main.class.isEnum());
        System.out.println("starts " + "abc".startsWith("ab") + " " + "abc".endsWith("c"));
        System.out.println("index " + "abca".indexOf('a', 1) + " " + "ab".replace('a', 'z'));
    }
}
