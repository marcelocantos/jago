package gen.walkstrings;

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
        StringBuilder b=new StringBuilder();String[] pieces={"a","Σ","ß","ﬃ","\u0301","\u200d","😀","\r\n","\t"};
        for(int i=0;i<count;i++){int op=r.nextInt(11);String v=pieces[r.nextInt(pieces.length)];int k=r.between(-1,b.length()+1);
         Out.op("string "+i+" op="+op+" idx="+k+" len="+b.length());
         try{switch(op){case 0:case 1:b.append(v);break;case 2:b.append((char)r.between(0xd800,0xdfff));break;case 3:b.insert(k,v);break;case 4:b.reverse();break;
         case 5:b.delete(k,k+3);break;case 6:Out.val(b.toString().toLowerCase().hashCode());break;case 7:Out.val(b.toString().toUpperCase().hashCode());break;case 8:Out.val(b.toString().indent(-2).hashCode());break;
         case 9:Out.val(b.toString().offsetByCodePoints(k,-2));break;default:Out.val(b.toString().regionMatches(true,k,v,0,1));}
         Out.state(b.toString().hashCode());if(b.length()>64)b.delete(0,32);}catch(Throwable e){Out.ex(e);}
        }
        Out.flush();
    }
}
