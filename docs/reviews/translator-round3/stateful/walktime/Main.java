package gen.walktime;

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
        String[] tokens={"u","uu","uuuu","MM","M","dd","d","DDD","Q","HH","ss","SSS","'x'","''","-","[","]","G","YYYY","L","n"};
        for(int i=0;i<count;i++){
         String p="";for(int k=0,n=r.between(1,7);k<n;k++)p+=tokens[r.nextInt(tokens.length)];
         int year=r.chance(60)?r.between(-2,2):r.between(-999999,999999);
         LocalDateTime t=LocalDateTime.of(year,r.between(1,12),r.between(1,28),r.nextInt(24),r.nextInt(60),r.nextInt(60),r.nextInt(1000000000));
         Out.op("time "+i+" "+p+" at "+t);
         try{var f=DateTimeFormatter.ofPattern(p);String s=f.format(t);Out.val(s);Out.val(LocalDate.parse(s,f));}catch(Throwable e){Out.ex(e);}
        }
        Out.flush();
    }
}
