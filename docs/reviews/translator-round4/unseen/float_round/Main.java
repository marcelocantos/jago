package cases.float_round;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    static double v=1.0000000000000002;
    public static void main(String[] args) throws Exception {
        System.out.println(Math.round(Math.nextDown(-0.5))+":"+Math.round(Math.nextDown(0.5)));
    }
}
