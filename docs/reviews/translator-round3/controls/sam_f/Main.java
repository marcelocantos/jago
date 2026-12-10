package cases.sam_f;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    interface Op{int f(int x);}
    public static void main(String[] args) throws Exception {
        Op op=x->x+3;System.out.println(op.f(4));
    }
}
