package cases.date_fraction;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        System.out.println(Instant.ofEpochSecond(-1,999999999).toEpochMilli()+":"+Instant.parse("1969-12-31T23:59:59.999999999Z"));
    }
}
