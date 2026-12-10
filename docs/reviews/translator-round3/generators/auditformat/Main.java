package gen.auditformat;

import gen.common.Out;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.*;
import java.util.stream.*;

public class Main {
    static void probe(int mode,int i) {
        String[] forms={"%1$#016.5a","%1$015.4g|%<e","%1$(,019.7f","%1$#+013x","%1$.1S","%1$05%"};
        Object[] values={Double.longBitsToDouble((long)i+1),new BigDecimal("9.99995E+123"),new BigDecimal("-0.00000005"),new BigInteger("-555555"),"ßx",null};
        Out.val(String.format(forms[mode],values[mode]));
    }

    public static void main(String[] args) {
        int seed=Integer.parseInt(args[0]);
        int count=Integer.parseInt(args[1]);
        int mode=seed%6;
        for(int i=0;i<count;i++){
            Out.op("format mode="+mode+" input="+i);
            try { probe(mode,i); } catch(Throwable t){ Out.ex(t); }
        }
        Out.flush();
    }
}
