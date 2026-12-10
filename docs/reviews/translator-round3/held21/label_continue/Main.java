package cases.label_continue;

import java.util.*;
import java.util.regex.*;
import java.util.stream.*;
import java.time.*;
import java.time.format.*;
import java.math.*;
import java.util.concurrent.*;

public class Main {
    
    public static void main(String[] args) throws Exception {
        int x=0;outer:for(int i=0;i<4;i++){for(int j=0;j<5;j++){if(j==i)continue outer;x+=10*i+j;}} System.out.println(x);
    }
}
