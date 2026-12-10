package cases.securerandom_tostring_object;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new java.security.SecureRandom();
        Object b=new java.security.SecureRandom();
        System.out.println("begin");
        Object value=a.toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
