package cases.drop_39;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object f(long x0) throws Exception;}
    static Object direct(java.util.concurrent.TimeUnit a) throws Exception {return a.toDays(1L);}
    static F ref(java.util.concurrent.TimeUnit a){return a::toDays;}
    static F lambda(java.util.concurrent.TimeUnit a){return (x0)->a.toDays(x0);}
    public static void main(String[] args) throws Exception {
        java.util.concurrent.TimeUnit a=TimeUnit.SECONDS;
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).f(1L)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).f(1L)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
