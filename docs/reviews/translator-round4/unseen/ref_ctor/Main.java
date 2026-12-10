package cases.ref_ctor;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    record R(String n){}
    public static void main(String[] args) throws Exception {
        Function<String,R> f=R::new;System.out.println(f.apply("ab").n());
    }
}
