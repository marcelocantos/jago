package cases.ref_array;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        IntFunction<String[][]> f=String[][]::new;System.out.println(f.apply(3).getClass().getName());
    }
}
