package cases.formatter_date_menu;

import java.util.*;
import java.util.function.*;
import java.util.stream.*;
import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.concurrent.*;

public class Main {
    public static void main(String[] args) throws Exception {
        for(char c:"HIk lMSLNpzZsQBbhAaCYyjmdeRTrDFc".replace(" ","").toCharArray()){String f="%1$t"+c+"/%1$T"+c;try{System.out.println(f+"="+String.format(f,0L));}catch(IllegalFormatException e){System.out.println(e);}}
    }
}
