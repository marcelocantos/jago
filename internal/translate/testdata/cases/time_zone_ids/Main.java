package cases.time_zone_ids;

import java.time.*;

/** The zone ids the runtime supports: fixed offsets and the UTC family. */
public class Main {
    public static void main(String[] args) {
        String[] ids = {"Z", "UTC", "GMT", "UT", "+05:30", "-08:00", "+01", "+0100", "-0830", "+18:00", "UTC+2", "UTC-03:30", "GMT+01:00", "UT+5", "UTC+0"};
        Instant i = Instant.ofEpochSecond(1_700_000_000L, 123_000_000);
        for (String id : ids) {
            try {
                ZoneId z = ZoneId.of(id);
                System.out.println(id + " -> id=" + z.getId() + " str=" + z + " cls=" + z.getClass().getSimpleName() + " odt=" + OffsetDateTime.ofInstant(i, z) + " ldt=" + LocalDateTime.ofInstant(i, z)
                        + " eqUtc=" + z.equals(ZoneOffset.UTC) + " eqSelf=" + z.equals(ZoneId.of(id)) + " hash=" + (z.hashCode() == ZoneId.of(id).hashCode()));
            } catch (RuntimeException e) {
                System.out.println(id + " -> " + e.getClass().getSimpleName() + ": " + e.getMessage());
            }
        }
        System.out.println(ZoneOffset.UTC + " " + ZoneOffset.ofHours(2) + " " + ZoneOffset.ofHoursMinutes(-5, -30) + " " + ZoneOffset.ofTotalSeconds(3661) + " " + ZoneOffset.of("+02:00").getTotalSeconds());
        System.out.println(ZoneId.of("UTC").equals(ZoneOffset.UTC) + " " + ZoneId.of("Z").equals(ZoneOffset.UTC) + " " + ZoneId.of("+00:00").equals(ZoneOffset.UTC) + " " + ZoneOffset.of("+02:00").equals(ZoneOffset.ofHours(2)));
    }
}
