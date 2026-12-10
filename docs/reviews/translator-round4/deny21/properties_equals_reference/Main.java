package cases.properties_equals_reference;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new Properties();
        Object b=new Properties();
        System.out.println("begin");
        java.util.function.Predicate<Object> call=a::equals; Object value=call.test(b);
        System.out.println(value == null ? "null" : "returned");
    }
}
