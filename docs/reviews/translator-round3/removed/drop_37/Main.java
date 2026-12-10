package cases.drop_37;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {void f(int x0) throws Exception;}
    static void direct(java.util.concurrent.Semaphore a) throws Exception {a.release(1);}
    static F ref(java.util.concurrent.Semaphore a){return a::release;}
    static F lambda(java.util.concurrent.Semaphore a){return (x0)->a.release(x0);}
    public static void main(String[] args) throws Exception {
        java.util.concurrent.Semaphore a=new Semaphore(20);
        try{direct(a);System.out.println("ok");}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{ref(a).f(1);System.out.println("ok");}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{lambda(a).f(1);System.out.println("ok");}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
