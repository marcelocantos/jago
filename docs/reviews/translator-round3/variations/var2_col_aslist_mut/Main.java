package cases.var2_col_aslist_mut;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        List l=Arrays.asList("a","b","c");try{l.set(1,8);}catch(ArrayStoreException e){System.out.println("store");}System.out.println(l);
    }
}
