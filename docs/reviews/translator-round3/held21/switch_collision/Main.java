package cases.switch_collision;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int f(String s){switch(s){case "Aa":return 7;case "BB":return 9;default:return 0;}}
    public static void main(String[] args) throws Exception {
        System.out.println(f("Aa")+":"+f("BB")+":"+f("C#"));
    }
}
