package cases.static_read_const;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static class C{static final int n=17;static{System.out.print("init");}}
    public static void main(String[] args) throws Exception {
        System.out.println(C.n);
    }
}
