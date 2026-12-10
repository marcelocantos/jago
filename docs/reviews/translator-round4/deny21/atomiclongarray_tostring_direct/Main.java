package cases.atomiclongarray_tostring_direct;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        var a=new java.util.concurrent.atomic.AtomicLongArray(2);
        Object b=new java.util.concurrent.atomic.AtomicLongArray(2);
        System.out.println("begin");
        Object value=a.toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
