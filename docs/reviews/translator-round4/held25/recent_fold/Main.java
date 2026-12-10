package cases.recent_fold;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        System.out.println(Stream.of(1,2,3).gather(Gatherers.<Integer,Integer>scan(()->0,(x,y)->x+y).andThen(Gatherers.windowFixed(2))).toList());
    }
}
