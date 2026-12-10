package cases.ref_static;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static int twice(int n){return n*2;}
    public static void main(String[] args) throws Exception {
        IntUnaryOperator f=Main::twice;System.out.println(f.applyAsInt(3));
    }
}
