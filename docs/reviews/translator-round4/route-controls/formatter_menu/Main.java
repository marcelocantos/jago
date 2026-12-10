package cases.formatter_menu;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        for(String c:new String[]{"b","B","h","H","s","S","c","C","d","o","x","X","e","E","f","g","G","a","A","%","n"}){Object v="cC".contains(c)?'x':"doxX".contains(c)?Integer.valueOf(-11):"eEfgGaA".contains(c)?(Object)Double.valueOf(-2.5):"ß";try{System.out.print(c+"["+String.format("%"+c,v)+"]");}catch(IllegalFormatException e){System.out.print(e);}}System.out.print(String.format("%1$ d|%1$+d|%1$(d|%1$05d|%1$,d|%1$-5d|%1$#x|%<X",17));
    }
}
