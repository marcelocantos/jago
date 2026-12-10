package cases.rules_generic;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
static <T> String text(T t){return t.toString();}
    public static void main(String[] args) throws Exception {
        System.out.println(text(ZoneOffset.UTC.getRules()));
    }
}
