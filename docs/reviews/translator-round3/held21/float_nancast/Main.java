package cases.float_nancast;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        double a=Double.NaN,b=Double.POSITIVE_INFINITY;System.out.println((int)a+":"+(long)b+":"+(byte)b);
    }
}
