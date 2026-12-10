package cases.resource_suppressed;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static class R implements AutoCloseable {int n;R(int n){this.n=n;}public void close(){throw new IllegalStateException("c"+n);}}
    public static void main(String[] args) throws Exception {
        try(R a=new R(1); R b=new R(2)){throw new IllegalArgumentException("body");}catch(Exception e){System.out.println(e.getMessage());for(Throwable t:e.getSuppressed())System.out.println(t.getMessage());}
    }
}
