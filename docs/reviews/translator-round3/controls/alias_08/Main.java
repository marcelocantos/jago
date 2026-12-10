package cases.alias_08;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object evaluate() throws Exception;}
    static Object direct(java.nio.charset.Charset a) throws Exception {return a.toString();}
    static F ref(java.nio.charset.Charset a){return a::toString;}
    static F lambda(java.nio.charset.Charset a){return ()->a.toString();}
    public static void main(String[] args) throws Exception {
        java.nio.charset.Charset a=java.nio.charset.StandardCharsets.UTF_8;
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).evaluate()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).evaluate()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
