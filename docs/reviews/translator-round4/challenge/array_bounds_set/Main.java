package cases.array_bounds_set;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static int boom(){throw new IllegalStateException("value");}
    public static void main(String[] args) throws Exception {
        int[] a={1};int i=-1;try{a[i]=boom();}catch(Throwable e){System.out.println(e);}
    }
}
