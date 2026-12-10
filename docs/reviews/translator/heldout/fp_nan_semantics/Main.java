package cases.fp_nan_semantics;

import java.util.*;

public class Main {
    public static void main(String[] args) {
        double nan = Double.NaN;
        double one = 1.0;
        System.out.println("cmp: "
            + (nan == nan) + " " + (nan != nan) + " "
            + (nan < one) + " " + (nan <= one) + " "
            + (nan > one) + " " + (nan >= one) + " "
            + (nan < nan) + " " + (nan > nan));

        float fnan = Float.NaN;
        System.out.println("fcmp: " + (fnan == fnan) + " " + (fnan != fnan) + " " + (fnan < 0f) + " " + (fnan > 0f));

        // Double.compare / Float.compare
        System.out.println("D.compare: "
            + Double.compare(nan, nan) + " "
            + Double.compare(nan, Double.POSITIVE_INFINITY) + " "
            + Double.compare(Double.POSITIVE_INFINITY, nan));
        System.out.println("F.compare: "
            + Float.compare(fnan, fnan) + " "
            + Float.compare(fnan, Float.POSITIVE_INFINITY));

        // Arrays.sort on double[] with NaN, -0.0, 0.0
        double[] arr = {3.0, Double.NaN, -1.0, 0.0, -0.0, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, Double.NaN, 1.0};
        Arrays.sort(arr);
        StringBuilder sb = new StringBuilder();
        for (double d : arr) {
            if (sb.length() > 0) sb.append(", ");
            sb.append(Double.toString(d));
        }
        System.out.println("Arrays.sort: " + sb);

        // List.sort on boxed Double
        List<Double> list = new ArrayList<>(Arrays.asList(2.0, Double.NaN, -0.0, 0.0, -5.0));
        list.sort(null);
        System.out.println("List.sort: " + list);

        // Boxed Double.equals & NaN as HashMap key and HashSet element
        Double d1 = Double.valueOf(Double.NaN);
        Double d2 = Double.valueOf(0.0 / 0.0);
        System.out.println("Double.equals(NaN,NaN): " + d1.equals(d2) + " hash==: " + (d1.hashCode() == d2.hashCode()));
        Map<Double, String> map = new HashMap<>();
        map.put(d1, "first");
        map.put(d2, "second");
        System.out.println("map size=" + map.size() + " get(NaN)=" + map.get(Double.NaN));

        Set<Double> set = new HashSet<>();
        set.add(d1);
        set.add(d2);
        System.out.println("set size=" + set.size() + " contains=" + set.contains(Double.NaN));
    }
}
