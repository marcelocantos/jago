package cases.var2_col_listof_copyof;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        Collection<String> c=args.length==0?null:List.of("x");try{System.out.println(List.copyOf(c));}catch(NullPointerException e){System.out.println(e.getMessage());}
    }
}
