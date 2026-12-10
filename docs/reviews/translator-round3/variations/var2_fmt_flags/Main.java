package cases.var2_fmt_flags;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        System.out.println(String.format("%(X",new BigInteger("-65537")));
    }
}
