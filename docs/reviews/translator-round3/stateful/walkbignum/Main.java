package gen.walkbignum;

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
        RoundingMode[] rm=RoundingMode.values();for(int i=0;i<count;i++){BigDecimal a=new BigDecimal(BigInteger.valueOf(r.nextLong()),r.between(-32,32));BigDecimal b=BigDecimal.valueOf(r.between(-12,12));MathContext mc=new MathContext(r.between(0,25),rm[i%rm.length]);Out.op("decimal "+i+" "+a+" / "+b+" "+mc);try{Out.val(a.divide(b,mc));Out.val(a.remainder(b,mc));Out.val(a.setScale(r.between(-12,12),mc.getRoundingMode()));}catch(Throwable e){Out.ex(e);}}
        Out.flush();
    }
}
