package cases.label_iter;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        var v=List.of("a","","bbb");int n=0;outer:for(var s:v){for(char c:s.toCharArray()){if(c=='b')continue outer;n+=c;}}System.out.println(n);
    }
}
