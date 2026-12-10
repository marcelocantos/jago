package gen.auditmaps;

import gen.common.Out;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.*;
import java.util.stream.*;

public class Main {
    static void probe(int mode,int i) {
        LinkedHashMap<String,Integer> base=new LinkedHashMap<>();
        for(int k=0;k<16;k++){String key="";for(int b=0;b<4;b++)key+=(k&(1<<b))==0?"Aa":"BB";base.put(key,k);}
        SequencedMap<String,Integer> v=base.reversed();String key=(i%2==0?null:"new")+""+i;
        switch(mode){
        case 0: v.compute(key,(a,b)->3);break;
        case 1: v.merge(key,1,(a,b)->a+b);break;
        case 2: v.putIfAbsent(key,null);break;
        case 3: v.putFirst(key,null);break;
        case 4: v.putLast(key,null);break;
        case 5: v.computeIfAbsent(key,a->null);break;}
        Out.val(base.firstEntry());Out.val(base.lastEntry());Out.state(base.keySet());
    }

    public static void main(String[] args) {
        int seed=Integer.parseInt(args[0]);
        int count=Integer.parseInt(args[1]);
        int mode=seed%6;
        for(int i=0;i<count;i++){
            Out.op("maps mode="+mode+" input="+i);
            try { probe(mode,i); } catch(Throwable t){ Out.ex(t); }
        }
        Out.flush();
    }
}
