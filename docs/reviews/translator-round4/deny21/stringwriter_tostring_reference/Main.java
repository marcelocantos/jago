package cases.stringwriter_tostring_reference;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new java.io.StringWriter();
        Object b=new java.io.StringWriter();
        System.out.println("begin");
        java.util.function.Supplier<Object> call=a::toString; Object value=call.get();
        System.out.println(value == null ? "null" : "returned");
    }
}
