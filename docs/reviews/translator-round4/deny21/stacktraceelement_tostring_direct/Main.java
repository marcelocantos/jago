package cases.stacktraceelement_tostring_direct;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        var a=new StackTraceElement("C","m","C.java",1);
        Object b=new StackTraceElement("C","m","C.java",1);
        System.out.println("begin");
        Object value=a.toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
