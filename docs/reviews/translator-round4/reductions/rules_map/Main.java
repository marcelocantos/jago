package cases.rules_map;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var m=new HashMap<Object,String>();m.put(ZoneOffset.UTC.getRules(),"ok");System.out.println(m.get(ZoneOffset.UTC.getRules()));
    }
}
