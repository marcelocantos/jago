package cases.atomic_int_double;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Number a=new java.util.concurrent.atomic.AtomicInteger(4);System.out.println(a.doubleValue());
    }
}
