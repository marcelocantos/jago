package cases.sorted_count;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        int[] n={0};long k=Stream.of(3,1).peek(v->n[0]++).sorted().limit(0).count();System.out.println(n[0]+":"+k);
    }
}
