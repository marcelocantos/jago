package cases.local_capture;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        int x=args.length+8;class R{int f(int y){return x+y;}}System.out.println(new R().f(x));
    }
}
