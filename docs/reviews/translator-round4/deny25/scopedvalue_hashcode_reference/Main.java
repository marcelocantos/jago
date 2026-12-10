package cases.scopedvalue_hashcode_reference;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=ScopedValue.newInstance();
        Object b=ScopedValue.newInstance();
        System.out.println("begin");
        java.util.function.Supplier<Object> call=a::hashCode; Object value=call.get();
        System.out.println(value == null ? "null" : "returned");
    }
}
