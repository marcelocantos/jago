package cases.generic_pollution;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        List raw=new ArrayList();raw.add(7);List<String> typed=raw;Object o=typed.get(0);System.out.println(o);try{System.out.println(typed.get(0).length());}catch(ClassCastException e){System.out.println("cast");}
    }
}
