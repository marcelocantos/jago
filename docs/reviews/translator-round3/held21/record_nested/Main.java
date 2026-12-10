package cases.record_nested;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    record R(Object x){}
    public static void main(String[] args) throws Exception {
        Object o=new R(new R(null));System.out.println(o instanceof R(R(String s)));
    }
}
