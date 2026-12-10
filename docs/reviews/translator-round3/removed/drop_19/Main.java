package cases.drop_19;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object f(int x0,int x1) throws Exception;}
    static Object direct(java.util.concurrent.atomic.AtomicInteger a) throws Exception {return a.weakCompareAndSetPlain(1,1);}
    static F ref(java.util.concurrent.atomic.AtomicInteger a){return a::weakCompareAndSetPlain;}
    static F lambda(java.util.concurrent.atomic.AtomicInteger a){return (x0,x1)->a.weakCompareAndSetPlain(x0,x1);}
    public static void main(String[] args) throws Exception {
        java.util.concurrent.atomic.AtomicInteger a=new java.util.concurrent.atomic.AtomicInteger(13);
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).f(1,1)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).f(1,1)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
