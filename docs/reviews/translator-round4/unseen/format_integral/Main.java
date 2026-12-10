package cases.format_integral;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try { System.out.print(String.format("%1$,(012d|%1$#016x|%1$#o",-12345)); } catch(IllegalFormatException e){System.out.println(e.toString());}
    }
}
