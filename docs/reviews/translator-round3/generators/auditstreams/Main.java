package gen.auditstreams;

import gen.common.Out;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.*;
import java.util.stream.*;

public class Main {
    static void probe(int mode,int i) {
        List<Integer> a=Arrays.asList(5,3,2,2,1,7);
        StringBuilder b=new StringBuilder();int n=i%4;
        var s=a.stream().peek(x->b.append(x)).sorted();
        switch(mode){
        case 0:Out.val(s.mapToInt(x->x).limit(0).sum());break;
        case 1:Out.val(s.mapToLong(x->x).skip(n).findFirst());break;
        case 2:Out.val(s.filter(x->x%2==0).limit(n).toList());break;
        case 3:Out.val(s.peek(x->b.append('x')).count());break;
        case 4:Out.val(s.flatMap(x->Stream.of(x,-x).onClose(()->b.append('c'))).limit(n).toList());break;
        case 5:Out.val(s.mapToDouble(x->x).limit(n).sum());break;}
        Out.state(b.toString());
    }

    public static void main(String[] args) {
        int seed=Integer.parseInt(args[0]);
        int count=Integer.parseInt(args[1]);
        int mode=seed%6;
        for(int i=0;i<count;i++){
            Out.op("streams mode="+mode+" input="+i);
            try { probe(mode,i); } catch(Throwable t){ Out.ex(t); }
        }
        Out.flush();
    }
}
