package cases.latch_handoff;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        int[] n={0};CountDownLatch l=new CountDownLatch(1);Thread t=new Thread(()->{n[0]=42;l.countDown();});t.start();l.await();System.out.println(n[0]);t.join();
    }
}
