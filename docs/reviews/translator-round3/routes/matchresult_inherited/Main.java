package cases.matchresult_inherited;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    static int f(MatchResult r){return r.end();}
    public static void main(String[] args) throws Exception {
        Matcher m=Pattern.compile("a").matcher("aba");m.find();System.out.println(f(m));
    }
}
