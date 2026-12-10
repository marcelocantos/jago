package cases.var1_cc_chm;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        var m=new ConcurrentHashMap<Integer,String>();for(int n=0;n<4;n++)m.put(n*16,"v");int c=0;for(int k:m.keySet()){c++;if(c==1)m.put(17,"w");}System.out.println(c+":"+m.size());
    }
}
