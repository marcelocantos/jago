package cases.integer_division;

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
        System.out.println(Arrays.toString(new BigInteger("-999999999999999999").divideAndRemainder(BigInteger.valueOf(19))));
    }
}
