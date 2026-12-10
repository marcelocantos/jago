package cases.eval_shift_long;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        long v=-8L; long shift=66; v>>>=shift++;System.out.println(v+":"+shift);
    }
}
