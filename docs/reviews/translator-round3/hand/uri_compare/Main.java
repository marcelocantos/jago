package cases.uri_compare;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        var a=java.net.URI.create("http://xy/%2f");var b=java.net.URI.create("http://XY/%2F");System.out.println(a.compareTo(b));
    }
}
