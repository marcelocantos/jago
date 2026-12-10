package cases.reentrantreadwritelock_readlock_tostring_collection;
import java.util.*;
import java.util.concurrent.*;
import java.time.*;

public class Main {
    public static void main(String[] args) {
        Object a=new java.util.concurrent.locks.ReentrantReadWriteLock().readLock();
        Object b=new java.util.concurrent.locks.ReentrantReadWriteLock().readLock();
        System.out.println("begin");
        Object value=List.of(a).toString();
        System.out.println(value == null ? "null" : "returned");
    }
}
