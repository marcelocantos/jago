package cases.tee;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        System.out.println(Stream.of(2,4,6).collect(Collectors.teeing(Collectors.counting(),Collectors.summingInt(Integer::intValue),(n,s)->n+":"+s)).toString());
    }
}
