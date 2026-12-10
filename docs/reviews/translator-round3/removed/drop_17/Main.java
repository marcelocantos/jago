package cases.drop_17;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {void f(int x0) throws Exception;}
    static void direct(java.util.concurrent.atomic.AtomicInteger a) throws Exception {a.setRelease(1);}
    static F ref(java.util.concurrent.atomic.AtomicInteger a){return a::setRelease;}
    static F lambda(java.util.concurrent.atomic.AtomicInteger a){return (x0)->a.setRelease(x0);}
    public static void main(String[] args) throws Exception {
        java.util.concurrent.atomic.AtomicInteger a=new java.util.concurrent.atomic.AtomicInteger(13);
        try{direct(a);System.out.println("ok");}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{ref(a).f(1);System.out.println("ok");}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{lambda(a).f(1);System.out.println("ok");}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
