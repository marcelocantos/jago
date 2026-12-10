package cases.r2_time_pattern_opt;

import java.time.format.DateTimeFormatter;

/** Optional sections and unmodelled pattern letters. The JVM accepts these patterns. */
public class Main {
    static String ex(Runnable r) {
        try { r.run(); return "ok"; }
        catch (Throwable t) { return t.getClass().getName() + ":" + t.getMessage(); }
    }

    public static void main(String[] args) {
        System.out.println("opt " + ex(() -> DateTimeFormatter.ofPattern("yyyy[-MM]")));
        System.out.println("zone " + ex(() -> DateTimeFormatter.ofPattern("yyyy-MM-dd z")));
        System.out.println("week " + ex(() -> DateTimeFormatter.ofPattern("YYYY-'W'ww")));
    }
}
