package cases.scopedvalue_hashcode_object;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=ScopedValue.newInstance();
        Object b=ScopedValue.newInstance();
        System.out.println("begin");
        Object value=a.hashCode();
        System.out.println(value == null ? "null" : "returned");
    }
}
