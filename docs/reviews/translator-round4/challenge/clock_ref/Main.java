package cases.clock_ref;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Object a=Clock.fixed(Instant.EPOCH,ZoneOffset.UTC);Predicate<Object> p=a::equals;System.out.println(p.test(Clock.fixed(Instant.EPOCH,ZoneOffset.UTC)));
    }
}
