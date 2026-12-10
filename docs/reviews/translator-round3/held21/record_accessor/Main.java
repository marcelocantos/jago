package cases.record_accessor;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    record R(int x){public int x(){System.out.print("read");return x+1;}}
    public static void main(String[] args) throws Exception {
        Object o=new R(3);if(o instanceof R(int n))System.out.println(n);
    }
}
