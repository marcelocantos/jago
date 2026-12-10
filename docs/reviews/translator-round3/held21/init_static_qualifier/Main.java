package cases.init_static_qualifier;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static Main q(){System.out.print("q");return null;} static int x=3;
    public static void main(String[] args) throws Exception {
        System.out.println(q().x++); System.out.println(x);
    }
}
