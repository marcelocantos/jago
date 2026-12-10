package cases.drop_01;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object f() throws Exception;}
    static Object direct(java.net.URI a) throws Exception {return a.getRawAuthority();}
    static F ref(java.net.URI a){return a::getRawAuthority;}
    static F lambda(java.net.URI a){return ()->a.getRawAuthority();}
    public static void main(String[] args) throws Exception {
        java.net.URI a=java.net.URI.create("http://u@h/p#f");
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).f()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).f()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
