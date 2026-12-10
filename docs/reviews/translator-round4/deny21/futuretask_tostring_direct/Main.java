package cases.futuretask_tostring_direct;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        var a=new FutureTask<Object>(()->"ok");
        Object b=new FutureTask<Object>(()->"ok");
        System.out.println("begin");
        Object value=a.toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
