package cases.date_era;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        System.out.println(LocalDate.of(0,2,29).format(DateTimeFormatter.ofPattern("uuuu yyyy DDD")));
    }
}
