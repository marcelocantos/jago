package cases.fp_neg_zero;

import java.util.*;

public class Main {
    public static void main(String[] args) {
        double pz = 0.0;
        double nz = -0.0;
        System.out.println("prim: == " + (pz == nz) + " < " + (nz < pz) + " > " + (nz > pz));
        System.out.println("1/nz=" + (1.0 / nz) + " 1/pz=" + (1.0 / pz));
        System.out.println("Double.equals: " + Double.valueOf(nz).equals(Double.valueOf(pz)));
        System.out.println("Double.compare: " + Double.compare(nz, pz) + " " + Double.compare(pz, nz) + " " + Double.compare(nz, nz));
        System.out.println("Float.compare: " + Float.compare(-0.0f, 0.0f) + " " + Float.compare(0.0f, -0.0f));
        System.out.println("D.hash: nz=" + Double.hashCode(nz) + " pz=" + Double.hashCode(pz));
        System.out.println("F.hash: nz=" + Float.hashCode(-0.0f) + " pz=" + Float.hashCode(0.0f));
        System.out.println("Math.min/max: min=" + Math.min(nz, pz) + " min2=" + Math.min(pz, nz) + " max=" + Math.max(nz, pz) + " max2=" + Math.max(pz, nz));

        Map<Double, String> hm = new HashMap<>();
        hm.put(nz, "neg");
        hm.put(pz, "pos");
        System.out.println("HashMap size=" + hm.size() + " get(-0.0)=" + hm.get(nz) + " get(0.0)=" + hm.get(pz));

        TreeSet<Double> ts = new TreeSet<>();
        ts.add(pz);
        ts.add(nz);
        System.out.println("TreeSet: " + ts);

        Map<Float, String> fhm = new HashMap<>();
        fhm.put(-0.0f, "fneg");
        fhm.put(0.0f, "fpos");
        System.out.println("Float HashMap size=" + fhm.size() + " get(-0.0f)=" + fhm.get(-0.0f) + " get(0.0f)=" + fhm.get(0.0f));
    }
}
