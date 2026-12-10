package gen.walkstreams;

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
        for(int i=0;i<count;i++){Integer[] x=new Integer[r.between(0,14)];for(int k=0;k<x.length;k++)x[k]=r.chance(30)?null:Integer.valueOf(r.between(-2,2));
         StringBuilder log=new StringBuilder();int n=r.between(0,4),z=r.nextInt(5);
         Stream<Integer> s=Arrays.stream(x).peek(v->log.append(v).append(';'));
         if(r.chance(70))s=s.sorted(Comparator.nullsFirst(Comparator.naturalOrder()));
         if(r.chance(50))s=s.distinct();if(r.chance(40))s=s.filter(v->v!=null);
         Out.op("streams "+i+" "+Arrays.toString(x)+" limit="+n+" terminal="+z);
         try{switch(z){case 0:Out.val(s.mapToInt(v->v).limit(n).sum());break;case 1:Out.val(s.flatMap(v->Stream.of(v,v).onClose(()->log.append('c'))).limit(n).toList());break;
         case 2:Out.val(s.skip(n).findFirst());break;case 3:Out.val(s.map(v->{log.append('m');return v;}).limit(n).count());break;default:Out.val(s.limit(n).collect(Collectors.groupingBy(v->v)));}
         }catch(Throwable e){Out.ex(e);}Out.state(log.toString());
        }
        Out.flush();
    }
}
