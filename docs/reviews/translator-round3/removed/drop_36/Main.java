package cases.drop_36;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object f() throws Exception;}
    static Object direct(java.util.concurrent.Semaphore a) throws Exception {return a.drainPermits();}
    static F ref(java.util.concurrent.Semaphore a){return a::drainPermits;}
    static F lambda(java.util.concurrent.Semaphore a){return ()->a.drainPermits();}
    public static void main(String[] args) throws Exception {
        java.util.concurrent.Semaphore a=new Semaphore(20);
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).f()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).f()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
