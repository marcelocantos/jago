package cases.hash_resize;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var m=new HashMap<String,Integer>(2);for(int i=0;i<32;i++)m.put("k"+i,i);m.put("Aa",1);m.put("BB",2);System.out.println(m.keySet());
    }
}
