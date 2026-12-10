package cases.eval_array_null;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int side(){System.out.print("s");return 0;}
    public static void main(String[] args) throws Exception {
        int[] a=null; try {a[side()]=side();}catch(NullPointerException e){System.out.println("N");}
    }
}
