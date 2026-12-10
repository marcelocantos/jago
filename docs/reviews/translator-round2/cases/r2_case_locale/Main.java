package cases.r2_case_locale;

import java.util.Locale;

/** Explicit Turkish and Lithuanian locales. Not the no-arg methods. */
public class Main {
    public static void main(String[] args) {
        Locale tr = Locale.forLanguageTag("tr");
        Locale lt = Locale.forLanguageTag("lt");
        Locale az = Locale.forLanguageTag("az");
        System.out.println("trI " + "i".toUpperCase(tr) + " " + "I".toLowerCase(tr));
        System.out.println("azI " + "i".toUpperCase(az) + " " + "I".toLowerCase(az));
        System.out.println("lt " + "i".toUpperCase(lt) + " " + "I".toLowerCase(lt) + " " + "j".toUpperCase(lt));
        System.out.println("title " + "ﬁle".toUpperCase(Locale.ROOT) + " " + "i".toUpperCase(Locale.ENGLISH));
    }
}
