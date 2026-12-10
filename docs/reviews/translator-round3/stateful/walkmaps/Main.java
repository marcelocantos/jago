package gen.walkmaps;

import gen.common.Out;
import gen.common.Rng;
import java.util.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.stream.*;

public class Main {
    public static void main(String[] args) {
        Rng r=new Rng(Long.parseLong(args[0]));
        int count=Integer.parseInt(args[1]);
        LinkedHashMap<String,Integer> m=new LinkedHashMap<>();SequencedMap<String,Integer> v=m.reversed();
        Iterator<String> it=m.keySet().iterator();
        for(int i=0;i<count;i++){
         int mask=r.nextInt(64);String k="";for(int j=0;j<6;j++)k+=(mask&(1<<j))!=0?"Aa":"BB";
         if(r.chance(30))k=null;int op=r.nextInt(12);Integer n=r.chance(60)?null:Integer.valueOf(r.nextInt(3));
         Out.op("map "+i+" op="+op+" key="+k+" val="+n);
         try{switch(op){case 0:v=v.reversed();break;case 1:v.putFirst(k,n);break;case 2:v.putLast(k,n);break;case 3:v.compute(k,(a,b)->n);break;case 4:Out.val(v.putIfAbsent(k,n));break;
         case 5:it=v.keySet().iterator();break;case 6:Out.val(it.next());break;case 7:it.remove();break;
         case 8:v.merge(k,n,(a,b)->null);break;case 9:Out.val(v.pollFirstEntry());break;case 10:m.put(k,n);break;default:Out.val(v.getOrDefault(k,9));}
         Out.state(m);}catch(Throwable t){Out.ex(t);}
        }
        Out.flush();
    }
}
