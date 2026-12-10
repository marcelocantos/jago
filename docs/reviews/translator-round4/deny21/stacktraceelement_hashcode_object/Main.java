package cases.stacktraceelement_hashcode_object;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new StackTraceElement("C","m","C.java",1);
        Object b=new StackTraceElement("C","m","C.java",1);
        System.out.println("begin");
        Object value=a.hashCode();
        System.out.println(value == null ? "null" : "returned");
    }
}
