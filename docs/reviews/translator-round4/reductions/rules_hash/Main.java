package cases.rules_hash;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        Object a=ZoneOffset.UTC.getRules(),b=ZoneOffset.UTC.getRules();System.out.println(a.hashCode()==b.hashCode());
    }
}
