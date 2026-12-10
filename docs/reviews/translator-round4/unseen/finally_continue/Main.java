package cases.finally_continue;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        int s=0; outer:for(int i=0;i<4;i++){try{s+=i;break outer;}finally{if(i<2)continue outer;s*=3;}}System.out.println(s);
    }
}
