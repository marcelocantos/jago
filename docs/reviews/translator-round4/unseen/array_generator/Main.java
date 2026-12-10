package cases.array_generator;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        List<Number> ns=List.of(1);Number[] a=ns.toArray(i->new Integer[i]);System.out.println(a.getClass().getName());
    }
}
