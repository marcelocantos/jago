// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Random;
import org.springframework.util.StringUtils;

// Records what Spring's StringUtils.parseLocale (the LocaleChangeInterceptor's
// parser) and the JDK's Locale answer for a fixed list of ?lang= values and a
// seeded random corpus drawn from the BCP 47 and Locale-constructor grammars.
// Each output line is: input TAB toLanguageTag TAB getLanguage, or
// input TAB !error (IllegalArgumentException) or input TAB !null.
public class Record {
    static final String[] LEGACY = {
        "art-lojban", "cel-gaulish", "en-gb-oed", "i-ami", "i-bnn", "i-default", "i-enochian", "i-hak",
        "i-klingon", "i-lux", "i-mingo", "i-navajo", "i-pwn", "i-tao", "i-tay", "i-tsu", "no-bok", "no-nyn",
        "sgn-be-fr", "sgn-be-nl", "sgn-ch-de", "zh-guoyu", "zh-hakka", "zh-min", "zh-min-nan", "zh-xiang",
    };
    static final String[] FIXED = {
        "de", "DE", "de_CH", "de-CH", "de_ch", " de", "zh_Hant_TW", "zh-Hant-TW", "_", "a", "en", "en_US", "en-US",
        "fr ", "fr fr", "fr fr x", "x", "iw", "iw_IL", "in", "ji", "he", "no_NO_NY", "ja_JP_JP", "th_TH_TH",
        "sr_RS_#Latn", "de__POSIX", "de_DE_POSIX", "de_DE_posix_abc", "de_DE_a_b", "de_DE_123", "de-DE-1996",
        "de-DE-1996-fonipa", "zh-yue", "zh-yue-HK", "und", "und-DE", "qaa", "de-", "-de", "de--CH", "DE-ch",
        "de-Latn", "de-latn-ch", "de-419", "de-CH-1", "en-US-u-ca-buddhist", "en-x-foo", "i-klingon", "x-foo",
        "de_DE_", "de__", "__x", "ü", "üb_DE", "de#x", "#", "-", "--", "es_419", "abcdefghi", "abcdefgh",
        "de_ABC", "de_123", "", " ", "  ", "de-CH-u-nu-thai-ca-buddhist", "de-DE-x-lvariant-POSIX",
        "en-a-bb-a-cc", "en-u-ca-buddhist-ca-gregory", "en-u-attr-ca-buddhist", "en-u-ca", "en-u-CA-Buddhist",
        "en-x-lvariant-abc-def", "en-US-POSIX-x-lvariant-abc", "en-u-nu-thai-x-private", "ja-JP-JP", "th-TH-TH",
        "ja-JP-u-ca-japanese", "en-t-de-latn", "en-T-DE", "en-z-zzz-a-aaa", "en-1-123", "en-u-ab-cd-ef",
        "en-u-0a-bc", "en-u-a0-bc", "en-x", "en-x-", "en-x-123456789", "en-u", "en-u-", "en-a-b", "x-lvariant-POSIX",
        "und-x-foo", "und-u-ca-buddhist", "abc-def-ghi-jkl-DE", "en-Latn-US-POSIX-1901-u-ca-x-a", "no-NO-NY",
        "nb", "nn", "no", "sh", "mo", "tl", "iw-IL-u-ca-hebrew", "EN-LATN-us", "en-us-posix", "zh-min-nan-TW",
        "I-KLINGON", "i-klingon-x-foo", "i-default-u-ca-buddhist", "en-GB-oed", "de-u-co-phonebk-ka-shifted",
        "de-u-co-phonebk-co-standard", "en-a-aaa-b-bbb-a-ccc", "en-u-ca-japanese-nu-thai-x-lvariant-JP",
        "en-u-ka-true", "en-a-true", "en-a-yes", "en-u-ka-yes-kb-true", "en-a-true-x", "en-a-true-true",
        "en-u-true", "en-u-kb-true-ka", "en-t-true-u-ka-true", "ja-JP-x-lvariant-JP", "th-TH-x-lvariant-TH",
        "ja-JP-u-nu-thai-x-lvariant-JP", "en-x-abc-lvariant-DEF", "en-x-lvariant", "en-x-LVARIANT-Ab-Cd", "en-x-Foo-Bar",
        "en-Latn-x-lvariant-1901", "en-u-attr-attr-ca", "en-u-zz-aaa-bbb-ab", "en-U-AA", "en-0-ab-9-cd-a-ef",
        "de.CH", "de!", "\uD83D\uDE00", "de\u0301", "de\u00a0", "\u01c5", "\u2160", "\u00aa", "de_CH.UTF-8", "\u0661\u0662", "de-\u0661",
    };
    static final String[] LANG = {"en", "de", "EN", "zh", "i", "x", "X", "und", "iw", "ji", "in", "no", "nb", "a",
        "abcdefghi", "tlh", "sgn", "art", "ja", "th", "sr", "qaa", "e1", "1", "", "é", "ab#"};
    static final String[] EXTLANG = {"abc", "ABC", "yue", "min", "nan"};
    static final String[] SCRIPT = {"Hant", "LATN", "latn", "Lat1", "Abcde"};
    static final String[] REGION = {"US", "us", "419", "1234", "JP", "TH", "NO", "u", "DEU", "12"};
    static final String[] VARIANT = {"1901", "POSIX", "posix", "abcde", "abcdefghi", "12", "JP", "TH", "NY", "1a2b",
        "lvariant", "x", "abc"};
    static final String[] SINGLETON = {"u", "U", "a", "t", "x", "X", "1", "z", "Z"};
    static final String[] SUBTAG = {"ca", "buddhist", "nu", "thai", "co", "phonebk", "attr1", "ab", "abcdefgh",
        "abcdefghi", "k", "lvariant", "POSIX", "12", "a0", "0a", "gregory", "CA", "Buddhist", "x", "u", "foo", "1"};
    static final String[] SEP = {"-", "-", "-", "-", "-", "_", " ", "--", "#"};

    static String pick(Random r, String[] from) { return from[r.nextInt(from.length)]; }

    public static void main(String[] args) {
        List<String> inputs = new ArrayList<>(List.of(FIXED));
        Random r = new Random(29_3);
        for (String tag : LEGACY) {
            inputs.add(tag);
            inputs.add(tag.toUpperCase(Locale.ROOT));
            inputs.add(tag + "-x-foo");
            inputs.add(tag + "-US");
            inputs.add(tag.replace('-', '_'));
        }
        for (int n = 0; n < 4000; n++) {
            List<String> parts = new ArrayList<>();
            if (r.nextInt(10) == 0) {
                parts.add(pick(r, LEGACY));
            } else {
                parts.add(pick(r, LANG));
            }
            if (r.nextInt(6) == 0) parts.add(pick(r, EXTLANG));
            if (r.nextInt(3) == 0) parts.add(pick(r, SCRIPT));
            if (r.nextInt(2) == 0) parts.add(pick(r, REGION));
            for (int v = r.nextInt(4) == 0 ? 1 + r.nextInt(3) : 0; v > 0; v--) parts.add(pick(r, VARIANT));
            for (int e = r.nextInt(3) == 0 ? 1 + r.nextInt(3) : 0; e > 0; e--) {
                parts.add(pick(r, SINGLETON));
                for (int s = r.nextInt(4); s > 0; s--) parts.add(pick(r, SUBTAG));
            }
            String sep = r.nextInt(5) == 0 ? pick(r, SEP) : "-";
            StringBuilder b = new StringBuilder();
            for (String p : parts) {
                if (b.length() > 0) b.append(r.nextInt(12) == 0 ? pick(r, SEP) : sep);
                b.append(p);
            }
            inputs.add(b.toString());
        }
        StringBuilder out = new StringBuilder();
        for (String in : new LinkedHashSet<>(inputs)) {
            out.append(in).append('\t');
            try {
                Locale l = StringUtils.parseLocale(in);
                if (l == null) {
                    out.append("!null");
                } else {
                    out.append(l.toLanguageTag()).append('\t').append(l.getLanguage());
                }
            } catch (IllegalArgumentException e) {
                out.append("!error");
            }
            out.append('\n');
        }
        System.out.print(out);
    }
}
