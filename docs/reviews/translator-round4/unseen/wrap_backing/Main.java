package cases.wrap_backing;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var l=new ArrayList<>(List.of(2,3));var u=Collections.unmodifiableList(l);l.set(0,5);System.out.println(u.reversed());
    }
}
