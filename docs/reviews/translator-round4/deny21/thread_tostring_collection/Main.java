package cases.thread_tostring_collection;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new Thread("r4");
        Object b=new Thread("r4");
        System.out.println("begin");
        Object value=List.of(a).toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
