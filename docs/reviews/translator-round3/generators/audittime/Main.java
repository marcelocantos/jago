package gen.audittime;

import gen.common.Out;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.*;
import java.util.stream.*;

public class Main {
    static void probe(int mode,int i) {
        String[] gram={"uuuu'-'DDD","yyyyMMdd","MMMdduuuu","uuuuMMdd","uuuu-MM-dd HH:mm:ss.SSSSSSSSS","uuuu'-Q'Q"};
        int[] yrs={0,-1,10000,-10001,2000,1900};int y=yrs[i%6];
        LocalDateTime d=LocalDateTime.of(y,2,28,23,59,58,123456789);
        DateTimeFormatter f=DateTimeFormatter.ofPattern(gram[mode]);String t=f.format(d);Out.val(t);
        Out.val(LocalDate.parse(t,f));
    }

    public static void main(String[] args) {
        int seed=Integer.parseInt(args[0]);
        int count=Integer.parseInt(args[1]);
        int mode=seed%6;
        for(int i=0;i<count;i++){
            Out.op("time mode="+mode+" input="+i);
            try { probe(mode,i); } catch(Throwable t){ Out.ex(t); }
        }
        Out.flush();
    }
}
