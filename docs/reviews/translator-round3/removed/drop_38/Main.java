package cases.drop_38;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object f(int x0) throws Exception;}
    static Object direct(java.util.concurrent.Semaphore a) throws Exception {return a.tryAcquire(1);}
    static F ref(java.util.concurrent.Semaphore a){return a::tryAcquire;}
    static F lambda(java.util.concurrent.Semaphore a){return (x0)->a.tryAcquire(x0);}
    public static void main(String[] args) throws Exception {
        java.util.concurrent.Semaphore a=new Semaphore(20);
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).f(1)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).f(1)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
