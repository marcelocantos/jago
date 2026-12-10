package cases.finally_replace;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static void f(){try{throw new IllegalArgumentException("a");}finally{throw new IllegalStateException("b");}}
    public static void main(String[] args) throws Exception {
        try{f();}catch(Exception e){System.out.println(e+" "+e.getSuppressed().length);}
    }
}
