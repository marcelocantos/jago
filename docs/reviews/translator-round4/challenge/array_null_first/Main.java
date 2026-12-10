package cases.array_null_first;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static int i(){System.out.print("I");return 0;}
    public static void main(String[] args) throws Exception {
        String[][] a=null;try{System.out.println(a[i()][i()]);}catch(Exception e){System.out.println(e.getMessage());}
    }
}
