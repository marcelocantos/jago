package cases.format_relative;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try { System.out.print(String.format("%2$s:%<s:%s:%<S","a","b")); } catch(IllegalFormatException e){System.out.println(e.toString());}
    }
}
