package cases.semaphore_subclass;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static class S extends Semaphore {S(){super(2);}}
    public static void main(String[] args) throws Exception {
        S s=new S();System.out.println(s.drainPermits());
    }
}
