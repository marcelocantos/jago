package cases.stacktraceelement_tostring_collection;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new StackTraceElement("C","m","C.java",1);
        Object b=new StackTraceElement("C","m","C.java",1);
        System.out.println("begin");
        Object value=List.of(a).toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
