package gen.deeplists;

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
        ArrayList<Integer> root=new ArrayList<>();for(int k=0;k<32;k++)root.add(k);
        List<Integer> view=root; ListIterator<Integer> live=root.listIterator();int depth=0;
        for(int i=0;i<count;i++){
         int op=r.nextInt(13); Integer v=r.chance(55)?null:Integer.valueOf(r.between(-2,2));Out.op("list "+i+" op="+op+" value="+v+" depth="+depth);
         try{switch(op){
         case 0: case 1: if(depth<9){view=view.subList(0,view.size());depth++;}break;
         case 2:view=view.reversed();break;case 3:live=view.listIterator();while(live.hasNext())live.next();break;
         case 4:Out.val(live.previous());break;case 5:live.add(v);break;
         case 6:live.remove();break;case 7:root.add(v);break;case 8:view.addFirst(v);break;
         case 9:Out.val(view.removeLast());break;case 10:view.replaceAll(x->x==null?0:x+1);break;
         case 11: if(!view.isEmpty())view.subList(0,1).clear();break;
         default:view=root;depth=0;if(root.size()>48)root.subList(0,40).clear();break;
         }Out.state(root);}catch(Throwable t){Out.ex(t);}
        }
        Out.flush();
    }
}
