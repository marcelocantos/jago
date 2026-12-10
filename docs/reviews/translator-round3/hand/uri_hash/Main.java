package cases.uri_hash;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        var u=java.net.URI.create("http://EXAMPLE:81/a%2f?q=%aa#x");System.out.println(u.hashCode());
    }
}
