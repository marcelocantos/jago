package cases.linked_order;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var m=new LinkedHashMap<String,Integer>(4,.75f,true);m.put("c",1);m.put("a",2);m.get("c");m.merge("a",4,Integer::sum);System.out.println(m.sequencedKeySet());
    }
}
