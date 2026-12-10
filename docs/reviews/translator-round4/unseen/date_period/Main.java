package cases.date_period;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        System.out.println(LocalDate.of(2024,2,29).plus(Period.of(1,-1,1)));
    }
}
