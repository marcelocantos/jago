package cases.close_partial;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static class R implements AutoCloseable { String n; R(String n){this.n=n;System.out.print("+"+n);} public void close(){System.out.print("-"+n);throw new IllegalStateException(n);} }
    static R fail(){throw new IllegalArgumentException("no");}
    public static void main(String[] args) throws Exception {
        try(R x=new R("x");R y=fail()){System.out.print("entered");}catch(Exception e){System.out.println(e+" "+Arrays.toString(e.getSuppressed()));}
    }
}
