package cases.zonerules_equals_collection;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=ZoneOffset.UTC.getRules();
        Object b=ZoneOffset.UTC.getRules();
        System.out.println("begin");
        Object value=List.of(a).equals(List.of(b));
        System.out.println(value == null ? "null" : "returned");
    }
}
