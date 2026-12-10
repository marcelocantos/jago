package review.json;

import com.fasterxml.jackson.annotation.JsonFormat;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.Date;

public class When {
    private LocalDate day;
    private LocalDateTime moment;
    @JsonFormat(pattern = "dd/MM/yyyy")
    private LocalDate stamped;
    @JsonFormat(shape = JsonFormat.Shape.STRING, pattern = "yyyy-MM-dd")
    private Date legacy;

    public LocalDate getDay() { return day; }
    public void setDay(LocalDate day) { this.day = day; }
    public LocalDateTime getMoment() { return moment; }
    public void setMoment(LocalDateTime moment) { this.moment = moment; }
    public LocalDate getStamped() { return stamped; }
    public void setStamped(LocalDate stamped) { this.stamped = stamped; }
    public Date getLegacy() { return legacy; }
    public void setLegacy(Date legacy) { this.legacy = legacy; }
}
