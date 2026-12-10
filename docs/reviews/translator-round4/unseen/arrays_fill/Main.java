package cases.arrays_fill;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        int[] a={1,2,3};try{Arrays.fill(a,2,1,7);}catch(Exception e){System.out.println(e+":"+Arrays.toString(a));}
    }
}
