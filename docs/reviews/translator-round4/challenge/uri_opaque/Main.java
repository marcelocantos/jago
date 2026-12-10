package cases.uri_opaque;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var u=java.net.URI.create("mailto:a%2fb@host");System.out.println(u.equals(java.net.URI.create("MAILTO:a%2Fb@host"))+":"+u.getRawSchemeSpecificPart());
    }
}
