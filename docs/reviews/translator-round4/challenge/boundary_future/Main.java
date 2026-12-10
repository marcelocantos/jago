package cases.boundary_future;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Object o=new CompletableFuture<>(); System.out.println(o.toString().contains("["));
    }
}
