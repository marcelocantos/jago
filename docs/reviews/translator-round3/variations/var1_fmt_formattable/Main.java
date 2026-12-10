package cases.var1_fmt_formattable;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static class F implements Formattable{public void formatTo(Formatter f,int flags,int w,int p){f.format("%d,%d,%d",flags,w,p);}public String toString(){return "wrong";}}
    public static void main(String[] args) throws Exception {
        Object f=new F();System.out.println(String.format("%-#12.3s",f));
    }
}
