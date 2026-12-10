package cases.scopedvalue_hashcode_collection;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=ScopedValue.newInstance();
        Object b=ScopedValue.newInstance();
        System.out.println("begin");
        Object value=List.of(a).hashCode();
        System.out.println(value == null ? "null" : "returned");
    }
}
