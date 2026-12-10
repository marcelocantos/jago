package cases.alias_25;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object evaluate() throws Exception;}
    static Object direct(java.util.concurrent.atomic.AtomicIntegerArray a) throws Exception {return a.toString();}
    static F ref(java.util.concurrent.atomic.AtomicIntegerArray a){return a::toString;}
    static F lambda(java.util.concurrent.atomic.AtomicIntegerArray a){return ()->a.toString();}
    public static void main(String[] args) throws Exception {
        java.util.concurrent.atomic.AtomicIntegerArray a=new java.util.concurrent.atomic.AtomicIntegerArray(2);
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).evaluate()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).evaluate()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
