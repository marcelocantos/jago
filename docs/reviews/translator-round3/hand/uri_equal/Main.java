package cases.uri_equal;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        var a=java.net.URI.create("xy:%aB");System.out.println(a.equals(java.net.URI.create("XY:%Ab")));
    }
}
