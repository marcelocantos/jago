package cases.float_signedzero;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        double z=-0.0;System.out.println(Double.doubleToLongBits(Math.min(0.0,z)));System.out.println(1.0/z);
    }
}
