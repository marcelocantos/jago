package cases.finally_throw;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int f(){try{throw new IllegalStateException();}finally{return 17;}}
    public static void main(String[] args) throws Exception {
        System.out.println(f());
    }
}
