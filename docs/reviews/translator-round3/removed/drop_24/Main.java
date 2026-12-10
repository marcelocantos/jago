package cases.drop_24;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object f(int x0,int x1) throws Exception;}
    static Object direct(java.util.concurrent.atomic.AtomicIntegerArray a) throws Exception {return a.getAndSet(1,1);}
    static F ref(java.util.concurrent.atomic.AtomicIntegerArray a){return a::getAndSet;}
    static F lambda(java.util.concurrent.atomic.AtomicIntegerArray a){return (x0,x1)->a.getAndSet(x0,x1);}
    public static void main(String[] args) throws Exception {
        java.util.concurrent.atomic.AtomicIntegerArray a=new java.util.concurrent.atomic.AtomicIntegerArray(2);
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).f(1,1)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).f(1,1)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
