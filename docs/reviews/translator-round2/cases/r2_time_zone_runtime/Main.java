package cases.r2_time_zone_runtime;

import java.time.ZoneId;
import java.time.ZoneOffset;

/** Region ids that are not compile-time constants, and fixed offsets that are allowed. */
public class Main {
    static String ex(Runnable r) {
        try { r.run(); return "ok"; }
        catch (Throwable t) { return t.getClass().getName() + ":" + t.getMessage(); }
    }

    public static void main(String[] args) {
        String paris = new StringBuilder("Europe/").append("Paris").toString();
        System.out.println("paris " + ex(() -> ZoneId.of(paris)));
        System.out.println("utc " + ZoneId.of("UTC"));
        System.out.println("z " + ZoneId.of("Z"));
        System.out.println("off " + ZoneId.of("UTC+02:00"));
        System.out.println("fixed " + ZoneOffset.ofHours(2));
        System.out.println("bad " + ex(() -> ZoneId.of("Not/AZone")));
    }
}
