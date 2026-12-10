package cases.enum_body;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    enum K { A{int f(){return 2;}}, B; int f(){return ordinal()+7;}}
    public static void main(String[] args) throws Exception {
        for(K k:K.values())System.out.println(k+":"+k.f());
    }
}
