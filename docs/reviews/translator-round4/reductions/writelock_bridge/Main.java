package cases.writelock_bridge;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var rw=new java.util.concurrent.locks.ReentrantReadWriteLock();var l=rw.writeLock();l.lock();try{System.out.println(l.getClass().getName());}finally{l.unlock();}
    }
}
