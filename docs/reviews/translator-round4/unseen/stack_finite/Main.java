package cases.stack_finite;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static int rec(int i){return i==0?0:1+rec(i-1);}
    public static void main(String[] args) throws Exception {
        System.out.println(rec(60));
    }
}
