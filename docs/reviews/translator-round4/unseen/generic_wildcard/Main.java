package cases.generic_wildcard;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static <T> void swap(List<T> l){l.set(1,l.set(0,l.get(1)));}
    public static void main(String[] args) throws Exception {
        List<?> l=new ArrayList<>(List.of("x","y")); swap(l);System.out.println(l);
    }
}
