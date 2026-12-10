package cases.polluted_compare;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        List<String> x=new ArrayList<>(List.of("s"));((List)x).add(2);try{System.out.println(Collections.min(x));}catch(Throwable e){System.out.println(e);}
    }
}
