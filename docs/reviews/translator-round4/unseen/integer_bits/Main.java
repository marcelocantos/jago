package cases.integer_bits;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static double v=1.0000000000000002;
    public static void main(String[] args) throws Exception {
        System.out.println(new BigInteger("-18446744073709551617").shiftRight(64).not());
    }
}
