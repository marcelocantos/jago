package cases.case_locale_reviewer;

public class Main {
    public static void main(String[] args) {
        String[] inputs = {
            "straße",
            "STRASSE",
            "\u0130", // İ
            "i",
            "I",
            "\u0131", // ı
            "ΟΔΥΣΣΕΥΣ", // Greek final sigma
            "Σ",
            "ΑΣ",
            "ΣΑ",
            "ΟΣΟΣ",
            "ΟΣ-ΟΣ",
            "ﬁle", // U+FB01 ligature
            "ǅ",   // U+01C5 titlecase
            "hello World 123"
        };
        for (String s : inputs) {
            String up = s.toUpperCase();
            String lo = s.toLowerCase();
            System.out.println(s + " | up=" + up + " (len=" + up.length() + ") | lo=" + lo + " (len=" + lo.length() + ")");
        }
        System.out.println("eqIC ß/SS: " + "ß".equalsIgnoreCase("SS"));
        System.out.println("eqIC Σ/ς: " + "Σ".equalsIgnoreCase("ς"));
        System.out.println("eqIC İ/i: " + "\u0130".equalsIgnoreCase("i"));
        System.out.println("eqIC ı/I: " + "\u0131".equalsIgnoreCase("I"));
    }
}
