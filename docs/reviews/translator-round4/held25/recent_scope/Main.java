package cases.recent_scope;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var s=ScopedValue.<String>newInstance();ScopedValue.where(s,"x").run(()->{try{ScopedValue.where(s,"y").run(()->{throw new IllegalStateException(s.get());});}catch(Exception e){System.out.print(e.getMessage());}System.out.print(s.get());});System.out.println(s.orElse("end"));
    }
}
