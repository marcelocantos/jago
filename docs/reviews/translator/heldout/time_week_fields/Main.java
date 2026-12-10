package cases.time_week_fields;

import java.time.LocalDate;
import java.time.temporal.WeekFields;

public class Main {
    public static void main(String[] args) {
        LocalDate[] dates = {
            LocalDate.of(2020, 12, 31),
            LocalDate.of(2021, 1, 1),
            LocalDate.of(2024, 1, 1),
            LocalDate.of(2024, 12, 30)
        };
        WeekFields iso = WeekFields.ISO;
        for (LocalDate d : dates) {
            System.out.println(d + " wby=" + d.get(iso.weekBasedYear()) + " w=" + d.get(iso.weekOfWeekBasedYear()));
        }
    }
}
