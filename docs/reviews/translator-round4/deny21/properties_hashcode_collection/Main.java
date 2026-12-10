package cases.properties_hashcode_collection;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new Properties();
        Object b=new Properties();
        System.out.println("begin");
        Object value=List.of(a).hashCode();
        System.out.println(value == null ? "null" : "returned");
    }
}
