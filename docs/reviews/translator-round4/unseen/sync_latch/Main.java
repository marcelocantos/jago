package cases.sync_latch;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        CountDownLatch l=new CountDownLatch(1);Thread t=new Thread(()->l.countDown());t.start();l.await();t.join();System.out.println(l.getCount());
    }
}
