package cases.constant_interface;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
interface I{int K=7;}static I touch(){System.out.print("t");return null;}
    public static void main(String[] args) throws Exception {
        I v=null;System.out.println((v=touch()).K);
    }
}
