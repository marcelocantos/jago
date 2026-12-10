package review;

import java.io.*;
import java.util.*;

/** Check the archived ancestry of every old explanation against the current explanations. */
public class ExplainParents {
    public static void main(String[] args) throws IOException {
        try(var input=new BufferedReader(new InputStreamReader(System.in))) {
            for(String line; (line=input.readLine())!=null;) {
                var f=line.split("\t");
                var via=new ArrayList<String>();
                for(String actual:f[2].split(",")) {
                    var parents=new TreeSet<String>();
                    Extensions.walk(actual,parents);
                    if(parents.contains(f[1])) via.add(actual);
                }
                System.out.println(line+"\t"+String.join(",",via));
            }
        }
    }
}
