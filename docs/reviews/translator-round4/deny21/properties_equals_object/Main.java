package cases.properties_equals_object;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new Properties();
        Object b=new Properties();
        System.out.println("begin");
        Object value=a.equals(b);
        System.out.println(value == null ? "null" : "returned");
    }
}
