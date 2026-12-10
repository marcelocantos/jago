package cases.r2_time_zone_const;

import java.time.ZoneId;

/** A constant region id must be refused at translation, not guessed. */
public class Main {
    public static void main(String[] args) {
        System.out.println(ZoneId.of("Europe/Paris"));
    }
}
