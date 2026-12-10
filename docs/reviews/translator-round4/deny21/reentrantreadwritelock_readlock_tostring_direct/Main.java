package cases.reentrantreadwritelock_readlock_tostring_direct;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        var a=new java.util.concurrent.locks.ReentrantReadWriteLock().readLock();
        Object b=new java.util.concurrent.locks.ReentrantReadWriteLock().readLock();
        System.out.println("begin");
        Object value=a.toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
