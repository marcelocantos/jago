package cases.mathcontext_hashcode_object;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new java.math.MathContext(4);
        Object b=new java.math.MathContext(4);
        System.out.println("begin");
        Object value=a.hashCode();
        System.out.println(value == null ? "null" : "returned");
    }
}
