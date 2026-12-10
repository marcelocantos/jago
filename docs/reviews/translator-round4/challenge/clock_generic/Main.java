package cases.clock_generic;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static <T> boolean eq(T a,T b){return a.equals(b);}
    public static void main(String[] args) throws Exception {
        System.out.println(eq(Clock.fixed(Instant.EPOCH,ZoneOffset.UTC),Clock.fixed(Instant.EPOCH,ZoneOffset.UTC)));
    }
}
