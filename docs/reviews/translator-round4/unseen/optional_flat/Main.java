package cases.optional_flat;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        try{Optional.of("x").flatMap(s->null);}catch(Exception e){System.out.println(e);}
    }
}
