package cases.eval_compound_byte;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        byte[] a={120,-120};int i=0; a[i++] += 15; a[i] -= 20;System.out.println(a[0]+":"+a[1]+":"+i);
    }
}
