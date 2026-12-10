package cases.stats_stream;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var s=IntStream.of(1).summaryStatistics();IntConsumer c=s;c.accept(13);System.out.println(s.getCount()+":"+s.getSum());
    }
}
