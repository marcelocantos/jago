package cases.format_general;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try { System.out.print(String.format("%1$-8.3S|%1$b|%1$h|%%|%n","ßeta")); } catch(IllegalFormatException e){System.out.println(e.toString());}
    }
}
