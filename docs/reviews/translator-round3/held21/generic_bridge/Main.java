package cases.generic_bridge;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface F<T>{T f(T x);} static class S implements F<String>{public String f(String s){return s+"!";}}
    public static void main(String[] args) throws Exception {
        F f=new S();try{System.out.println(f.f(4));}catch(ClassCastException e){System.out.println("bridge");}
    }
}
