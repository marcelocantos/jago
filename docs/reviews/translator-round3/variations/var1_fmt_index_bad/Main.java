package cases.var1_fmt_index_bad;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        try{System.out.println(String.format("%C",0x110000));}catch(Exception e){System.out.println(e.getClass().getSimpleName()+":"+e.getMessage());}
    }
}
