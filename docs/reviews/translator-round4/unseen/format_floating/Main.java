package cases.format_floating;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try { System.out.print(String.format("%1$+020.4e|%1$,(14.4f|%1$#.0a|%1$.7g",-0.03125)); } catch(IllegalFormatException e){System.out.println(e.toString());}
    }
}
