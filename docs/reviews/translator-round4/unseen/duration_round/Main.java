package cases.duration_round;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        System.out.println(Duration.ofNanos(-1000001).toMillis()+":"+Duration.ofNanos(-1000001));
    }
}
