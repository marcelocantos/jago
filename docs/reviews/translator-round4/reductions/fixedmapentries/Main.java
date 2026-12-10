package cases.fixedmapentries;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var e=Map.entry("service",17);var s=new HashSet<>(Set.of(e));System.out.println(s.contains(Map.entry("service",17))+":"+s.hashCode());
    }
}
