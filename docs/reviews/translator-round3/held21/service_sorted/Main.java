package cases.service_sorted;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int seen;
    public static void main(String[] args) throws Exception {
        long n=Stream.of(3,1,2).peek(x->seen++).sorted().mapToInt(x->x).limit(0).sum();System.out.println(n+":"+seen);
    }
}
