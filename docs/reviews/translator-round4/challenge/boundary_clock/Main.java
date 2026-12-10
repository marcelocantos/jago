package cases.boundary_clock;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Object a=Clock.fixed(Instant.EPOCH,ZoneOffset.UTC), b=Clock.fixed(Instant.EPOCH,ZoneOffset.UTC); System.out.println(a.equals(b));
    }
}
