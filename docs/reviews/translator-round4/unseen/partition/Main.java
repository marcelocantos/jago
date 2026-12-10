package cases.partition;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        System.out.println(Stream.of(1,2,3,4).collect(Collectors.partitioningBy(x->x%2==0,Collectors.summingInt(x->x))));
    }
}
