package cases.regex_unsupported;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        String s=args.length==0?"\\X":"ok";System.out.println(java.util.regex.Pattern.compile(s).matcher("a").find());
    }
}
