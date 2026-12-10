package cases.drop_40;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object f() throws Exception;}
    static Object direct(java.util.concurrent.TimeUnit a) throws Exception {return a.toChronoUnit();}
    static F ref(java.util.concurrent.TimeUnit a){return a::toChronoUnit;}
    static F lambda(java.util.concurrent.TimeUnit a){return ()->a.toChronoUnit();}
    public static void main(String[] args) throws Exception {
        java.util.concurrent.TimeUnit a=TimeUnit.SECONDS;
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).f()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).f()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
