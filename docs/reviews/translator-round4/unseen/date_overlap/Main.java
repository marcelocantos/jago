package cases.date_overlap;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var z=LocalDateTime.of(2024,11,3,1,30).atZone(ZoneId.of("America/New_York"));System.out.println(z.toInstant()+":"+z.withLaterOffsetAtOverlap().toInstant());
    }
}
