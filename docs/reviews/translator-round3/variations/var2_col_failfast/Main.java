package cases.var2_col_failfast;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        List<Integer> a=new LinkedList<>(List.of(2,3,4,5));var it=a.subList(1,4).listIterator();it.next();a.remove(0);try{System.out.println(it.previous());}catch(ConcurrentModificationException e){System.out.println("stale");}
    }
}
