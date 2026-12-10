package cases.number_widen;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static long call(Number n){return n.longValue();}
    public static void main(String[] args) throws Exception {
        var n=new java.util.concurrent.atomic.AtomicInteger(17);System.out.println(call(n));
    }
}
