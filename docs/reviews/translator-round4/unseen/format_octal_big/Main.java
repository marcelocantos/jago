package cases.format_octal_big;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try { System.out.print(String.format("%#(022o",new BigInteger("-12345678"))); } catch(IllegalFormatException e){System.out.println(e.toString());}
    }
}
