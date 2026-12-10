package cases.format_character;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try { System.out.print(String.format("%1$4c|%1$-4C",0x10428)); } catch(IllegalFormatException e){System.out.println(e.toString());}
    }
}
