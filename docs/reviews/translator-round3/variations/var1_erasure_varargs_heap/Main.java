package cases.var1_erasure_varargs_heap;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        Object o=new Integer[]{2};try{Object[] ref=(Object[])o;System.out.println(ref.length);}catch(Exception e){System.out.println(e.getClass().getSimpleName());}
    }
}
