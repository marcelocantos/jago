package cases.read_state;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var rw=new java.util.concurrent.locks.ReentrantReadWriteLock();var lock=rw.readLock();lock.lock();try{Object view=lock;System.out.println(view.toString().contains("[Read locks = 1]"));}finally{lock.unlock();}
    }
}
