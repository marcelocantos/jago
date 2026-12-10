package cases.tree_comparator;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var m=new TreeMap<String,Integer>((a,b)->Integer.compare(a.length(),b.length()));m.put("x",1);m.put("y",2);System.out.println(m+":"+m.containsKey("z"));
    }
}
