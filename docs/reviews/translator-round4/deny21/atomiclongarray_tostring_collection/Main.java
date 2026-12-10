package cases.atomiclongarray_tostring_collection;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new java.util.concurrent.atomic.AtomicLongArray(2);
        Object b=new java.util.concurrent.atomic.AtomicLongArray(2);
        System.out.println("begin");
        Object value=List.of(a).toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
