package cases.max_raw;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        List xs=List.of(new Object());try{Object x=Collections.max(xs);System.out.println(x.getClass().getSimpleName());}catch(ClassCastException e){System.out.println("cast");}
    }
}
