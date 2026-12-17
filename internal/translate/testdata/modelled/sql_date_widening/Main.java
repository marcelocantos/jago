package cases.sql_date_widening;

// A java.sql.Date, Time or Timestamp read as a java.util.Date, as
// PetClinic's JdbcVisitRowMapperExt does with ResultSet.getDate: Java
// widens it with no cast, the translator's Go types for the two differ.
public class Main {
    static long millisOf(java.util.Date d) { return d.getTime(); }

    public static void main(String[] args) {
        java.sql.Date date = java.sql.Date.valueOf("2013-01-02");
        java.util.Date widened = date;
        System.out.println(widened.getTime() == date.getTime());
        System.out.println(millisOf(date) == date.getTime());
        java.sql.Timestamp ts = new java.sql.Timestamp(86_400_000L * 400 + 3_723_000L);
        java.util.Date tsWide = ts;
        System.out.println(tsWide.getTime() + " " + millisOf(ts));
        java.sql.Time time = java.sql.Time.valueOf("10:20:30");
        java.util.Date timeWide = time;
        System.out.println(timeWide.getTime() == time.getTime());
        java.sql.Date none = null;
        java.util.Date noneWide = none;
        System.out.println(noneWide == null);
        // The one PetClinic writes: a util.Date's millis into a new sql.Date.
        System.out.println(new java.sql.Date(widened.getTime()).toLocalDate());
    }
}
