package cases.record_compact;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    record R(String x,int y){R{x=x.strip();y+=x.length();}}
    public static void main(String[] args) throws Exception {
        System.out.println(new R(" x ",4));
    }
}
