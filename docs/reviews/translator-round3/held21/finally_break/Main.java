package cases.finally_break;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        int x=0; outer:while(x<8){try{x++;break outer;}finally{if(x<3)continue;}}System.out.println(x);
    }
}
