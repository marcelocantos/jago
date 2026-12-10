package cases.generic_polluted;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        List<String> l=new ArrayList<>();((List)l).add(12);try{for(String s:l)System.out.print(s);}catch(ClassCastException e){System.out.println(e);}
    }
}
