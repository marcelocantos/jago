package gen.auditstrings;

import gen.common.Out;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.*;
import java.util.stream.*;

public class Main {
    static void probe(int mode,int i) {
        String[] s={"AΣ\u0301A","ß\u0130","a\r\n \r","a\u000B \nb","\uD801\uDC00Σ","X\u0307\u0301Σ"};
        String a=s[i%6];switch(mode){
        case 0:Out.val(a.toLowerCase());break;case 1:Out.val(a.indent(-1));break;
        case 2:Out.val(a.stripIndent());break;case 3:Out.val(a.regionMatches(true,-1,a,-1,-1));break;
        case 4:Out.val(a.lastIndexOf("",Integer.MAX_VALUE));break;
        case 5:StringBuilder b=new StringBuilder(a);b.insert(i%(a.length()+1),b);Out.val(b.toString());break;}
    }

    public static void main(String[] args) {
        int seed=Integer.parseInt(args[0]);
        int count=Integer.parseInt(args[1]);
        int mode=seed%6;
        for(int i=0;i<count;i++){
            Out.op("strings mode="+mode+" input="+i);
            try { probe(mode,i); } catch(Throwable t){ Out.ex(t); }
        }
        Out.flush();
    }
}
