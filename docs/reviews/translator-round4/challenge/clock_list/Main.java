package cases.clock_list;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var a=Clock.fixed(Instant.EPOCH,ZoneOffset.UTC);var b=Clock.fixed(Instant.EPOCH,ZoneOffset.UTC);System.out.println(List.of(a).equals(List.of(b)));
    }
}
