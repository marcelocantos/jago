package cases.time_offset_uuid;

import java.time.Instant;
import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.time.temporal.ChronoUnit;
import java.util.Date;
import java.util.TreeSet;
import java.util.UUID;

public class Main {
    public static void main(String[] args) {
        ZoneOffset plus2 = ZoneOffset.ofHours(2);
        ZoneOffset minus = ZoneOffset.of("-05:30");
        System.out.println(plus2 + " " + minus + " " + ZoneOffset.UTC + " " + minus.getTotalSeconds() + " " + ZoneOffset.ofHoursMinutes(1, 15) + " " + ZoneOffset.of("+0930") + " " + ZoneId.of("UTC").equals(ZoneOffset.UTC) + " " + ZoneId.of("+03:00"));
        OffsetDateTime a = OffsetDateTime.of(LocalDateTime.of(2024, 3, 10, 12, 0), plus2);
        OffsetDateTime b = OffsetDateTime.parse("2024-03-10T04:30:00-05:30");
        OffsetDateTime c = OffsetDateTime.parse("2024-03-10T10:00:00Z");
        System.out.println(a + " " + b + " " + c + " " + OffsetDateTime.parse("2024-12-31T23:59:59.123456+01:00"));
        System.out.println(a.isEqual(b) + " " + a.equals(b) + " " + a.isEqual(c) + " " + a.compareTo(b) + " " + a.compareTo(c) + " " + a.isBefore(c.plusSeconds(1)) + " " + a.toInstant() + " " + a.toEpochSecond());
        System.out.println(a.withOffsetSameInstant(ZoneOffset.UTC) + " " + a.withOffsetSameLocal(minus) + " " + a.getOffset() + " " + a.toLocalDateTime() + " " + a.getHour() + " " + a.plusHours(13) + " " + a.minusDays(10) + " " + a.plus(1, ChronoUnit.MONTHS) + " " + a.hashCode());
        Instant i = Instant.ofEpochSecond(1_700_000_000L, 5_000_000);
        System.out.println(i.atOffset(plus2) + " " + OffsetDateTime.ofInstant(i, ZoneOffset.UTC) + " " + LocalDateTime.ofInstant(i, minus) + " " + LocalDateTime.of(2024, 1, 1, 0, 0).atOffset(plus2).toInstant());
        try {
            OffsetDateTime.parse("2024-03-10T12:00:00");
        } catch (java.time.format.DateTimeParseException e) {
            System.out.println(e.getMessage());
        }
        try {
            ZoneOffset.of("+25:00");
        } catch (java.time.DateTimeException e) {
            System.out.println(e.getMessage());
        }
        Date d = new Date(1_700_000_000_123L);
        Date epoch = new Date(0);
        System.out.println(d + " | " + epoch + " | " + d.getTime() + " " + d.after(epoch) + " " + d.before(epoch) + " " + d.compareTo(epoch) + " " + d.equals(new Date(1_700_000_000_123L)) + " " + d.hashCode() + " " + d.toInstant() + " " + Date.from(Instant.EPOCH).getTime());
        d.setTime(-1000);
        System.out.println(d + " " + d.toInstant());
        UUID u = UUID.fromString("123e4567-e89b-12d3-a456-426614174000");
        UUID v = new UUID(0x0123456789abcdefL, 0xfedcba9876543210L);
        System.out.println(u + " " + v + " " + u.version() + " " + u.variant() + " " + v.variant() + " " + u.hashCode() + " " + v.hashCode() + " " + u.compareTo(v) + " " + u.equals(UUID.fromString("123E4567-E89B-12D3-A456-426614174000")) + " " + u.getMostSignificantBits() + " " + u.getLeastSignificantBits());
        UUID named = UUID.nameUUIDFromBytes(new byte[] {104, 101, 108, 108, 111});
        System.out.println(named + " " + named.version() + " " + UUID.fromString("1-2-3-4-5"));
        UUID r = UUID.randomUUID();
        System.out.println(r.version() + " " + r.variant() + " " + r.toString().length() + " " + r.equals(UUID.fromString(r.toString())) + " " + (r.equals(UUID.randomUUID())));
        TreeSet<UUID> sorted = new TreeSet<>();
        sorted.add(v);
        sorted.add(u);
        sorted.add(new UUID(-1L, 0L));
        System.out.println(sorted);
        try {
            UUID.fromString("not-a-uuid");
        } catch (IllegalArgumentException e) {
            System.out.println(e.getMessage());
        }
    }
}
