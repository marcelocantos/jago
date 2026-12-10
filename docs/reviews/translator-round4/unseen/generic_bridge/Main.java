package cases.generic_bridge;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    interface I<T>{T f(T t);} static class C implements I<String>{public String f(String s){return s.trim();}}
    public static void main(String[] args) throws Exception {
        I i=new C();try{System.out.println(i.f(12));}catch(ClassCastException e){System.out.println(e.getMessage());}
    }
}
