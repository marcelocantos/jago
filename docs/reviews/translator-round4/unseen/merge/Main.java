package cases.merge;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        System.out.println((Object)Stream.of("ab","ac","zz").collect(Collectors.toMap(s->s.charAt(0),s->s,(a,b)->a+"/"+b,LinkedHashMap::new)));
    }
}
