package cases.atomic_long_double;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Number a=new java.util.concurrent.atomic.AtomicLong(4);System.out.println(a.doubleValue());
    }
}
