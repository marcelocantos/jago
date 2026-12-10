package cases.ref_default;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    interface F{int apply(int n);default int twice(int n){return apply(apply(n));}}
    public static void main(String[] args) throws Exception {
        F f=x->x+7;System.out.println(f.twice(3));
    }
}
