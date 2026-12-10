package cases.eval_array_bounds;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int side(){System.out.print("r");return 1;}
    public static void main(String[] args) throws Exception {
        int[] a={2}; try{a[side()]+=side();}catch(IndexOutOfBoundsException e){System.out.println("B");}
    }
}
