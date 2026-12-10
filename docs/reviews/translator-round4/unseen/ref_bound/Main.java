package cases.ref_bound;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        Supplier<String> f=new StringBuilder("A").append(2)::toString;System.out.println(f.get());
    }
}
