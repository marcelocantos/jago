package cases.var2_col_sublist_nest;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        List<Integer> a=new LinkedList<>(List.of(1,2,3,4));var b=a.subList(0,3);var c=b.subList(1,3);c.add(0,9);System.out.println(a+"/"+b+"/"+c);
    }
}
