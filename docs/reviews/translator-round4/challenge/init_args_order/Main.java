package cases.init_args_order;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static int arg(){System.out.print("arg");return 2;}static class C{static int n=ready();static int ready(){System.out.print("init");return 1;}C(int v){System.out.print(v);}}
    public static void main(String[] args) throws Exception {
        new C(arg());
    }
}
