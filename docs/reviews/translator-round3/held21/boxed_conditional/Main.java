package cases.boxed_conditional;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        Integer n=null;boolean b=args.length==0;try{Integer x=b?n:1;System.out.println(x);}catch(NullPointerException e){System.out.println("unbox");}
    }
}
