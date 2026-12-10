package cases.sync_recursive;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var m=new ConcurrentHashMap<String,Integer>();try{m.computeIfAbsent("x",k->m.computeIfAbsent(k,q->2));}catch(Exception e){System.out.println(e);}
    }
}
