package cases.raw_optional;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Optional<String> a=(Optional)Optional.of(4);try{System.out.println(a.map(String::trim));}catch(Exception e){System.out.println(e);}
    }
}
