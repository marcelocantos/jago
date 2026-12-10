package cases.string_case_mapping;

/** Case mapping: every code point, the one-to-many mappings, the final sigma. */
public class Main {
    static String show(String s) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            sb.append(c < 0x7f && c > 0x20 ? String.valueOf(c) : String.format("\\u%04X", (int) c));
        }
        return sb.toString();
    }

    public static void main(String[] args) {
        // A digest of the mapping of every code point.
        long h = 17;
        int upChanged = 0, loChanged = 0, expanded = 0, charUp = 0, charLo = 0;
        for (int cp = 0; cp <= 0x10FFFF; cp++) {
            if (cp >= 0xD800 && cp <= 0xDFFF) continue;
            String s = new String(Character.toChars(cp));
            String u = s.toUpperCase();
            String l = s.toLowerCase();
            h = h * 31 + u.hashCode();
            h = h * 31 + l.hashCode();
            h = h * 31 + Character.toUpperCase(cp);
            h = h * 31 + Character.toLowerCase(cp);
            if (!u.equals(s)) upChanged++;
            if (!l.equals(s)) loChanged++;
            if (u.codePointCount(0, u.length()) > 1) expanded++;
            if (Character.toUpperCase(cp) != cp) charUp++;
            if (Character.toLowerCase(cp) != cp) charLo++;
        }
        System.out.println("digest=" + h + " up=" + upChanged + " lo=" + loChanged + " expanded=" + expanded + " charUp=" + charUp + " charLo=" + charLo);
        // The char versions.
        long hc = 0;
        for (int c = 0; c <= 0xFFFF; c++) {
            hc = hc * 31 + Character.toUpperCase((char) c);
            hc = hc * 31 + Character.toLowerCase((char) c);
        }
        System.out.println("char digest=" + hc);

        String[] words = {"ﬁle", "ﬂoor", "ﬀ", "ﬃ", "ﬆ", "straße", "STRASSE", "ŉ", "ǰ", "ΐ", "ΰ", "և", "ẖ", "ᾳ", "ᾼ", "ᾈ", "ῼ", "ǅ", "ǆ", "Ǉ", "ǈ",
                "İ", "ı", "I", "i", "ΟΣ", "ΟΣ-ΟΣ", "ΟΣ ΟΣ", "ΑΣ.", "Σ", "ΣΑΣ", "ΑΣΑ", "ΣΑ", "ΑΣ'ΑΣ", "ΑΣ1", "1ΑΣ", "Α1Σ", "ΑΣ́", "ΑΣ­", "ΑΣ,",
                "ΑΣ_ΑΣ", "ΑΣ!", "ΑΣΣ", "ΑΣΣΑ", "ΑΣ ΣΑ", "ΑΣ-", "-ΑΣ", "ΑΣ-1", "ΑΣ।", "ΧΑΣΤΑΣ", "ΟΔΥΣΣΕΥΣ", "ΜΑΪΟΣ", "ΔΙΟΝΥΣΟΣ", "ΛΟΓΟΣ ΤΟΥ ΑΝΘΡΩΠΟΥ",
                "ǅ", "ᲀ", "ᲈ", "Ꙃ", "ⴀ", "Ⴀ", "ꭰ", "Ꭰ", "ª", "º", "µ", "ÿ", "Ÿ", "ƛ", "ẞ", "ß", "ǈ", "𐐀", "𐐨", "𑢠", "𑣀", "𞤀", "𞤢"};
        for (String w : words) {
            System.out.println(show(w) + " lo=" + show(w.toLowerCase()) + " up=" + show(w.toUpperCase()));
        }
        // Mixed text.
        String text = "Ὀδυσσεύς ΟΔΥΣΣΕΎΣ αΣ, ΑΣ. The QUICK brown fox ΣΑΣ éàü ÉÀÜ ß→SS ﬁne Ǆ";
        System.out.println(text.toLowerCase());
        System.out.println(text.toUpperCase());
        System.out.println(Character.toUpperCase('ß') + " " + Character.toUpperCase('ÿ') + " " + Character.toLowerCase('İ') + " " + Character.toUpperCase('ı') + " " + (int) Character.toUpperCase('ŉ'));
        System.out.println(Character.toUpperCase(0x10428) + " " + Character.toLowerCase(0x10400) + " " + Character.toUpperCase(0x1E922));
    }
}
