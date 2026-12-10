package cases.clock_hashcode_direct;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        var a=Clock.fixed(Instant.EPOCH,ZoneOffset.UTC);
        Object b=Clock.fixed(Instant.EPOCH,ZoneOffset.UTC);
        System.out.println("begin");
        Object value=a.hashCode();
        System.out.println(value == null ? "null" : "returned");
    }
}
