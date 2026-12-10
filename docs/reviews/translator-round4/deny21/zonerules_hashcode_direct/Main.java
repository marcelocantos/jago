package cases.zonerules_hashcode_direct;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        var a=ZoneOffset.UTC.getRules();
        Object b=ZoneOffset.UTC.getRules();
        System.out.println("begin");
        Object value=a.hashCode();
        System.out.println(value == null ? "null" : "returned");
    }
}
