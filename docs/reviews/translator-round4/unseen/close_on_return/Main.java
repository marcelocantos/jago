package cases.close_on_return;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static class R implements AutoCloseable { String n; R(String n){this.n=n;System.out.print("+"+n);} public void close(){System.out.print("-"+n);throw new IllegalStateException(n);} }
    static int f(){try(R x=new R("x");R y=new R("y")){return 3;}}
    public static void main(String[] args) throws Exception {
        try{System.out.println(f());}catch(Exception e){System.out.println(e+" "+Arrays.toString(e.getSuppressed()));}
    }
}
