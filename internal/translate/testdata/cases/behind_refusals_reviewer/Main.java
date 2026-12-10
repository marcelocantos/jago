package cases.behind_refusals_reviewer;

import java.math.*;
import java.time.*;
import java.time.format.*;
import java.util.*;

public class Main {
    enum Op { ADD, SUB, MUL }

    public static void main(String[] args) {
        // 1. -0.0 vs 0.0 (without Float.hashCode)
        double pz = 0.0, nz = -0.0;
        System.out.println("nz: eq=" + Double.valueOf(nz).equals(Double.valueOf(pz))
            + " cmp=" + Double.compare(nz, pz) + " hash=" + Double.hashCode(nz) + "/" + Double.hashCode(pz)
            + " min=" + Math.min(nz, pz) + " max=" + Math.max(nz, pz));
        Map<Double, String> hm = new HashMap<>();
        hm.put(nz, "neg"); hm.put(pz, "pos");
        System.out.println("nz map=" + hm.size() + " " + hm.get(nz) + " " + hm.get(pz));

        // 2. String surrogates (without codePointBefore)
        String s = "a\uD83D\uDE00b";
        String hi = s.substring(1, 2);
        String lo = s.substring(2, 3);
        System.out.println("surr: len=" + s.length() + " cp1=" + Integer.toHexString(s.codePointAt(1))
            + " cp2=" + Integer.toHexString(s.codePointAt(2))
            + " rejoin=" + (hi + lo).equals("\uD83D\uDE00")
            + " idx=" + s.indexOf(0x1F600));

        // 3. StringBuilder reverse with surrogates (without sb.codePointAt)
        StringBuilder sb = new StringBuilder("a\uD83D\uDE00b\uD834\uDD1Ec");
        sb.reverse();
        String rev = sb.toString();
        System.out.println("sbRev: " + rev + " cp1=" + Integer.toHexString(rev.codePointAt(1))
            + " cp4=" + Integer.toHexString(rev.codePointAt(4)));

        // 4. EnumMap via Map interface
        Map<Op, String> em = new EnumMap<>(Op.class);
        em.put(Op.MUL, "m"); em.put(Op.ADD, "a"); em.put(Op.SUB, "s");
        System.out.println("EnumMap: " + em);

        // 5. Duration negative formatting (without Period.negated)
        System.out.println("dur: " + Duration.ofMillis(-1500) + " | " + Duration.ofSeconds(-1, 500_000_000)
            + " | " + Duration.ofSeconds(-2, 1_000_000) + " | " + Duration.ofMinutes(-90)
            + " | " + Duration.ofNanos(-1) + " | " + Duration.ofSeconds(-3661, 500_000_000));

        // 6. DateTimeFormatter SMART parse of 2023-02-29 & invalid date parse message
        DateTimeFormatter df = DateTimeFormatter.ofPattern("yyyy-MM-dd");
        System.out.println("smart 2023-02-29=" + LocalDate.parse("2023-02-29", df));
        try {
            LocalDate.parse("2023-02-29");
        } catch (DateTimeParseException e) {
            System.out.println("iso 2023-02-29: " + e.getClass().getSimpleName());
        }

        // 7. BigDecimal new(double) vs valueOf vs HashSet
        BigDecimal a = new BigDecimal("1.0"), b = new BigDecimal("1.00");
        Set<BigDecimal> bds = new HashSet<>();
        bds.add(a); bds.add(b);
        System.out.println("bd: eq=" + a.equals(b) + " cmp=" + a.compareTo(b) + " hs=" + bds.size()
            + " dbl=" + new BigDecimal(0.1) + " val=" + BigDecimal.valueOf(0.1));
    }
}
