package cases.unnamed_lambda;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        java.util.function.BiFunction<Integer,Integer,Integer> f=(_,y)->y+9;System.out.println(f.apply(null,4));
    }
}
