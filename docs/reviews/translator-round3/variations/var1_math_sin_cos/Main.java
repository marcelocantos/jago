package cases.var1_math_sin_cos;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        double x=0x1.ffffffffffffep1023;System.out.println(Long.toHexString(Double.doubleToRawLongBits(Math.cos(x))));System.out.println(Long.toHexString(Double.doubleToRawLongBits(StrictMath.cos(x))));
    }
}
