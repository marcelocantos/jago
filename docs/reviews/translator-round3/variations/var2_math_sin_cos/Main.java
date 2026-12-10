package cases.var2_math_sin_cos;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        double x=Double.NEGATIVE_INFINITY;System.out.println(Long.toHexString(Double.doubleToRawLongBits(Math.cos(x))));System.out.println(Long.toHexString(Double.doubleToRawLongBits(StrictMath.cos(x))));
    }
}
