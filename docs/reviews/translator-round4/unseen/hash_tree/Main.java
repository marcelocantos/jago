package cases.hash_tree;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var m=new HashMap<String,Integer>(64);for(int i=0;i<32;i++){String s="";for(int j=0;j<5;j++)s+=(i&(1<<j))==0?"Aa":"BB";m.put(s,i);}System.out.println(m.values());
    }
}
