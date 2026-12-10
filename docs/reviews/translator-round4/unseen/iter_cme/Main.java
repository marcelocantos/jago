package cases.iter_cme;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var l=new ArrayList<>(List.of(1,2,3));var it=l.iterator();it.next();l.remove(2);System.out.print(it.hasNext()+":");try{it.next();}catch(Exception e){System.out.println(e);}
    }
}
