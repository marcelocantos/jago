package cases.stacktraceelement_equals_reference;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new StackTraceElement("C","m","C.java",1);
        Object b=new StackTraceElement("C","m","C.java",1);
        System.out.println("begin");
        java.util.function.Predicate<Object> call=a::equals; Object value=call.test(b);
        System.out.println(value == null ? "null" : "returned");
    }
}
