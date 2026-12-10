package cases.drop_35;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {void f() throws Exception;}
    static void direct(java.util.concurrent.Semaphore a) throws Exception {a.acquireUninterruptibly();}
    static F ref(java.util.concurrent.Semaphore a){return a::acquireUninterruptibly;}
    static F lambda(java.util.concurrent.Semaphore a){return ()->a.acquireUninterruptibly();}
    public static void main(String[] args) throws Exception {
        java.util.concurrent.Semaphore a=new Semaphore(20);
        try{direct(a);System.out.println("ok");}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{ref(a).f();System.out.println("ok");}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{lambda(a).f();System.out.println("ok");}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
