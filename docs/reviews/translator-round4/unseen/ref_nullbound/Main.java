package cases.ref_nullbound;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        String s=null;try{Supplier<String> f=s::trim;System.out.print("made");}catch(NullPointerException e){System.out.println("N");}
    }
}
