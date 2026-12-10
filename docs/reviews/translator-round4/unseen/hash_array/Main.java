package cases.hash_array;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        int[] a={1};System.out.println(a.toString().startsWith("[I@")+":"+(a.hashCode()==System.identityHashCode(a)));
    }
}
