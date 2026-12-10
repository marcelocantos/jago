package cases.switch_null;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int f(String s){return switch(s){case null->8;case "x"->9;default->0;};}
    public static void main(String[] args) throws Exception {
        System.out.println(f(null));
    }
}
