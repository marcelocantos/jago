package cases.rules_lambda;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Object a=ZoneOffset.UTC.getRules();Supplier<String> f=()->a.toString();System.out.println(f.get());
    }
}
