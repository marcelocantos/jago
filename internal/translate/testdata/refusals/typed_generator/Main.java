package cases.typed_generator;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        List<String> l=List.of("x");IntFunction gen=String[]::new;Object a=l.toArray(gen);System.out.println(a.getClass().getName());
    }
}
