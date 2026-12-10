package cases.stream_elide;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        int[] a={0};System.out.println(Stream.of(1,2,3).map(x->{a[0]++;return x;}).count()+":"+a[0]);
    }
}
