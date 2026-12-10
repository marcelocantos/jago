package cases.sync_reentrant;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static synchronized int f(int n){return n==0?0:1+f(n-1);}
    public static void main(String[] args) throws Exception {
        System.out.println(f(4));
    }
}
