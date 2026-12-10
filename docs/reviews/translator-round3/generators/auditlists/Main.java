package gen.auditlists;

import gen.common.Out;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.*;
import java.util.stream.*;

public class Main {
    static void probe(int mode,int i) {
        List<Integer> base=new ArrayList<>(); for(int k=0;k<18;k++)base.add(k);
        List<Integer> v=base; for(int k=0;k<6;k++)v=v.subList(1,v.size());
        ListIterator<Integer> it=v.listIterator();it.next();
        switch(mode){
        case 0: v.reversed().add(0,null); break;
        case 1: base.remove(0); break;
        case 2: v.removeIf(x->{if(x==8)throw new IllegalStateException("stop"); return x%2==0;}); break;
        case 3: v.addAll(v.subList(1,3)); break;
        case 4: v.sort((x,y)->y-x); break;
        case 5: v.replaceAll(x->x+1);break;
        }
        Out.state(base); Out.val(it.next());
    }

    public static void main(String[] args) {
        int seed=Integer.parseInt(args[0]);
        int count=Integer.parseInt(args[1]);
        int mode=seed%6;
        for(int i=0;i<count;i++){
            Out.op("lists mode="+mode+" input="+i);
            try { probe(mode,i); } catch(Throwable t){ Out.ex(t); }
        }
        Out.flush();
    }
}
