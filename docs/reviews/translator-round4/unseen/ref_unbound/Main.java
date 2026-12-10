package cases.ref_unbound;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        ToIntFunction<String> f=String::length;System.out.println(f.applyAsInt("ab"));
    }
}
