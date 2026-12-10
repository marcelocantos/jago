package cases.uri_ascii;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        System.out.println(java.net.URI.create("http://x/e\u0301?q=a\u030A").toASCIIString());
    }
}
