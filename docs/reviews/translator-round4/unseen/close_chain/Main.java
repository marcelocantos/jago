package cases.close_chain;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static class R implements AutoCloseable { String n; R(String n){this.n=n;System.out.print("+"+n);} public void close(){System.out.print("-"+n);throw new IllegalStateException(n);} }
    public static void main(String[] args) throws Exception {
        try(R a=new R("a");R b=new R("b")){throw new IllegalArgumentException("body");}catch(Exception e){System.out.println(e+" "+Arrays.toString(e.getSuppressed()));}
    }
}
