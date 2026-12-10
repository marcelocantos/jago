package gen.walkformat;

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
        String[] flags={"","0","-","+#","(",",","+0","##","<"};String[] conv={"a","g","f","e","x","X","c","s","S","tF","tQ","%","n"};
        for(int i=0;i<count;i++){String f="%"+(r.chance(30)?"1$":"")+flags[r.nextInt(flags.length)]+(r.chance(75)?String.valueOf(r.between(1,27)):"")+(r.chance(65)?"."+r.nextInt(21):"")+conv[r.nextInt(conv.length)];
         Object x;switch(r.nextInt(8)){case 0:x=Double.longBitsToDouble(r.nextLong());break;case 1:x=Double.longBitsToDouble(r.nextInt(100)+1);break;case 2:x=new BigDecimal(BigInteger.valueOf(r.nextLong()),r.between(-40,40));break;case 3:x=BigInteger.valueOf(r.nextLong());break;case 4:x=Integer.valueOf(r.between(-3,1114114));break;case 5:x="ßﬀ";break;case 6:x=LocalDate.of(-1,1,1);break;default:x=null;}
         Out.op("format "+i+" "+f+" arg="+x);try{Out.val(String.format(f,x));}catch(Throwable t){Out.ex(t);}
        }
        Out.flush();
    }
}
