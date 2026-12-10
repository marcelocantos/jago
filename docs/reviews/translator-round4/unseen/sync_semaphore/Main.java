package cases.sync_semaphore;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Semaphore s=new Semaphore(2);System.out.println(s.tryAcquire(2)+":"+s.availablePermits());
    }
}
