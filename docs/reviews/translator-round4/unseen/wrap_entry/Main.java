package cases.wrap_entry;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var m=new HashMap<String,Integer>();m.put("a",3);var e=Collections.unmodifiableMap(m).entrySet().iterator().next();try{e.setValue(9);}catch(Exception x){System.out.println(x+":"+e);}
    }
}
