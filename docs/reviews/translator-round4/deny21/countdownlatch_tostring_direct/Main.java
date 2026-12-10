package cases.countdownlatch_tostring_direct;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        var a=new CountDownLatch(1);
        Object b=new CountDownLatch(1);
        System.out.println("begin");
        Object value=a.toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
