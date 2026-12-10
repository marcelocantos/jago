package cases.drop_28;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object f(String x0) throws Exception;}
    static Object direct(java.util.regex.Matcher a) throws Exception {return a.replaceAll("x");}
    static F ref(java.util.regex.Matcher a){return a::replaceAll;}
    static F lambda(java.util.regex.Matcher a){return (x0)->a.replaceAll(x0);}
    public static void main(String[] args) throws Exception {
        java.util.regex.Matcher a=Pattern.compile("(?<x>a)").matcher("aa");
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).f("x")));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).f("x")));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
