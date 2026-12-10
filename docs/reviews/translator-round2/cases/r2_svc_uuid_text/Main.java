package cases.r2_svc_uuid_text;

import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.List;
import java.util.Objects;
import java.util.UUID;

/** UUID, charsets, character class, radix parsing, and specified hash codes. */
public class Main {
    record Row(String city, int n) {}

    static String ex(Runnable r) {
        try { r.run(); return "ok"; }
        catch (Throwable t) { return t.getClass().getName() + ":" + t.getMessage(); }
    }

    public static void main(String[] args) {
        byte[] utf = "jago-é".getBytes(StandardCharsets.UTF_8);
        System.out.println(Arrays.toString(utf));
        System.out.println(new String(utf, StandardCharsets.UTF_8));
        byte[] lat = "é".getBytes(StandardCharsets.ISO_8859_1);
        System.out.println(Arrays.toString(lat));
        System.out.println(UUID.nameUUIDFromBytes("jago".getBytes(StandardCharsets.UTF_8)));
        System.out.println(UUID.fromString("123e4567-e89b-12d3-a456-426614174000"));
        System.out.println(ex(() -> UUID.fromString("not-a-uuid")));
        System.out.println(Character.isLetter('A') + " " + Character.isDigit('7') + " " + Character.isWhitespace('\u00A0') + " " + Character.isLetter(0x1F600));
        System.out.println(Integer.parseInt("ff", 16) + " " + Long.parseLong("-10", 8) + " " + Integer.parseInt("11", 2));
        System.out.println(ex(() -> Integer.parseInt("12", 2)));
        System.out.println(Objects.hash("a", 1, null));
        System.out.println(List.of(1, 2, 3).hashCode());
        System.out.println(new Row("a", 2).hashCode() + " " + new Row("a", 2));
        System.out.println(Arrays.hashCode(new int[]{1, 2}));
    }
}
