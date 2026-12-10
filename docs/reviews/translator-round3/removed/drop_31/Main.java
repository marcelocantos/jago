package cases.drop_31;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F {Object f() throws Exception;}
    static Object direct(java.util.regex.Pattern a) throws Exception {return a.asMatchPredicate();}
    static F ref(java.util.regex.Pattern a){return a::asMatchPredicate;}
    static F lambda(java.util.regex.Pattern a){return ()->a.asMatchPredicate();}
    public static void main(String[] args) throws Exception {
        java.util.regex.Pattern a=Pattern.compile("a");
        try{System.out.println(String.valueOf(direct(a)));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(ref(a).f()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
        try{System.out.println(String.valueOf(lambda(a).f()));}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
