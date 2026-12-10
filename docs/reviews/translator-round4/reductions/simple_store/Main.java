package cases.simple_store;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static int f(){System.out.print("bill");return 2;}static class Bad{static int n=fail();static int fail(){throw new IllegalStateException("x");}}
    public static void main(String[] args) throws Exception {
        try{Bad.n=f();}catch(ExceptionInInitializerError e){System.out.print("init-failed");}
    }
}
