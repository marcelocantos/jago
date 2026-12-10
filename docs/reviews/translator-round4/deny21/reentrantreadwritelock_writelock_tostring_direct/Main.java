package cases.reentrantreadwritelock_writelock_tostring_direct;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        var a=new java.util.concurrent.locks.ReentrantReadWriteLock().writeLock();
        Object b=new java.util.concurrent.locks.ReentrantReadWriteLock().writeLock();
        System.out.println("begin");
        Object value=a.toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
