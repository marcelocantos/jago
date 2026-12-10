package cases.format_temporal;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try { System.out.print(String.format("%1$tF %1$tT %1$tN %1$tz %1$tp",0L)); } catch(IllegalFormatException e){System.out.println(e.toString());}
    }
}
