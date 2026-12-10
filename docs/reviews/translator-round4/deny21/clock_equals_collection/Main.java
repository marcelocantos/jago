package cases.clock_equals_collection;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=Clock.fixed(Instant.EPOCH,ZoneOffset.UTC);
        Object b=Clock.fixed(Instant.EPOCH,ZoneOffset.UTC);
        System.out.println("begin");
        Object value=List.of(a).equals(List.of(b));
        System.out.println(value == null ? "null" : "returned");
    }
}
