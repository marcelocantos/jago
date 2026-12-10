package cases.mathcontext_hashcode_collection;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new java.math.MathContext(4);
        Object b=new java.math.MathContext(4);
        System.out.println("begin");
        Object value=List.of(a).hashCode();
        System.out.println(value == null ? "null" : "returned");
    }
}
