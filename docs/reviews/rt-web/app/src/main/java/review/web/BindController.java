package review.web;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.web.bind.annotation.CookieValue;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import review.dto.Color;

@RestController
@RequestMapping("/rv/bind")
public class BindController {
    @GetMapping("/path/str/{v}") public String pathStr(@PathVariable String v) { return v; }
    @GetMapping("/path/int/{v}") public int pathInt(@PathVariable int v) { return v; }
    @GetMapping("/path/long/{v}") public long pathLong(@PathVariable long v) { return v; }
    @GetMapping("/path/short/{v}") public short pathShort(@PathVariable short v) { return v; }
    @GetMapping("/path/byte/{v}") public byte pathByte(@PathVariable byte v) { return v; }
    @GetMapping("/path/float/{v}") public float pathFloat(@PathVariable float v) { return v; }
    @GetMapping("/path/double/{v}") public double pathDouble(@PathVariable double v) { return v; }
    @GetMapping("/path/bool/{v}") public boolean pathBool(@PathVariable boolean v) { return v; }
    @GetMapping("/path/integer/{v}") public Integer pathInteger(@PathVariable Integer v) { return v; }
    @GetMapping("/path/char/{v}") public String pathChar(@PathVariable char v) { return String.valueOf(v); }
    @GetMapping("/path/decimal/{v}") public BigDecimal pathDec(@PathVariable BigDecimal v) { return v; }
    @GetMapping("/path/bigint/{v}") public BigInteger pathBig(@PathVariable BigInteger v) { return v; }
    @GetMapping("/path/uuid/{v}") public UUID pathUuid(@PathVariable UUID v) { return v; }
    @GetMapping("/path/enum/{v}") public String pathEnum(@PathVariable Color v) { return v.name(); }
    @GetMapping("/path/date/{v}") public LocalDate pathDate(@PathVariable @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate v) { return v; }
    @GetMapping("/path/time/{v}") public LocalTime pathTime(@PathVariable @DateTimeFormat(iso = DateTimeFormat.ISO.TIME) LocalTime v) { return v; }
    @GetMapping("/path/dt/{v}") public LocalDateTime pathDt(@PathVariable @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) LocalDateTime v) { return v; }
    @GetMapping("/path/inst/{v}") public Instant pathInst(@PathVariable @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) Instant v) { return v; }
    @GetMapping("/path/pat/{v}") public LocalDate pathPat(@PathVariable @DateTimeFormat(pattern = "dd/MM/yyyy") LocalDate v) { return v; }
    @GetMapping("/path/style/{v}") public String pathStyle(@PathVariable @DateTimeFormat(style = "S-") LocalDate v) { return String.valueOf(v); }
    @GetMapping("/path/odt/{v}") public String pathOdt(@PathVariable @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) OffsetDateTime v) { return v.toString(); }
    @GetMapping("/path/plain/{v}") public String pathPlain(@PathVariable LocalDate v) { return String.valueOf(v); }
    @GetMapping("/path/named/{item-id}") public String pathNamed(@PathVariable("item-id") String id) { return id; }
    @GetMapping({"/path/opt", "/path/opt/{v}"}) public String pathOpt(@PathVariable(required = false) String v) { return v == null ? "null" : v; }

    @GetMapping("/param/req") public String req(@RequestParam String v) { return v; }
    @GetMapping("/param/opt") public String opt(@RequestParam(required = false) String v) { return v == null ? "null" : v; }
    @GetMapping("/param/def") public int def(@RequestParam(defaultValue = "7") int v) { return v; }
    @GetMapping("/param/def-str") public String defStr(@RequestParam(defaultValue = "zz") String v) { return v; }
    @GetMapping("/param/def-empty") public String defEmpty(@RequestParam(name = "v", defaultValue = "") String v) { return "[" + v + "]"; }
    @GetMapping("/param/named") public String named(@RequestParam("item-id") String id) { return id; }
    @GetMapping("/param/int") public int pint(@RequestParam int v) { return v; }
    @GetMapping("/param/long") public long plong(@RequestParam long v) { return v; }
    @GetMapping("/param/short") public short pshort(@RequestParam short v) { return v; }
    @GetMapping("/param/byte") public byte pbyte(@RequestParam byte v) { return v; }
    @GetMapping("/param/float") public float pfloat(@RequestParam float v) { return v; }
    @GetMapping("/param/double") public double pdouble(@RequestParam double v) { return v; }
    @GetMapping("/param/bool") public boolean pbool(@RequestParam boolean v) { return v; }
    @GetMapping("/param/boolean") public Boolean pBoolean(@RequestParam Boolean v) { return v; }
    @GetMapping("/param/integer") public Integer pinteger(@RequestParam(required = false) Integer v) { return v; }
    @GetMapping("/param/prim-opt") public String primOpt(@RequestParam(required = false) int v) { return Integer.toString(v); }
    @GetMapping("/param/decimal") public BigDecimal pdec(@RequestParam BigDecimal v) { return v; }
    @GetMapping("/param/bigint") public BigInteger pbig(@RequestParam BigInteger v) { return v; }
    @GetMapping("/param/uuid") public UUID puuid(@RequestParam UUID v) { return v; }
    @GetMapping("/param/enum") public String penum(@RequestParam Color v) { return v.name(); }
    @GetMapping("/param/enum-opt") public String penumOpt(@RequestParam(required = false) Color v) { return v == null ? "null" : v.name(); }
    @GetMapping("/param/date") public LocalDate pdate(@RequestParam @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate v) { return v; }
    @GetMapping("/param/time") public LocalTime ptime(@RequestParam @DateTimeFormat(iso = DateTimeFormat.ISO.TIME) LocalTime v) { return v; }
    @GetMapping("/param/dt") public LocalDateTime pdt(@RequestParam @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) LocalDateTime v) { return v; }
    @GetMapping("/param/pat") public LocalDate ppat(@RequestParam @DateTimeFormat(pattern = "yyyy.MM.dd") LocalDate v) { return v; }
    @GetMapping("/param/list") public List<String> list(@RequestParam List<String> v) { return v; }
    @GetMapping("/param/ints") public List<Integer> ints(@RequestParam List<Integer> v) { return v; }
    @GetMapping("/param/optional") public Optional<String> optional(@RequestParam Optional<String> v) { return v; }
    @GetMapping("/param/opt-int") public Optional<Integer> optInt(@RequestParam Optional<Integer> v) { return v; }
    @GetMapping("/param/map") public Map<String, String> map(@RequestParam Map<String, String> all) { return all; }
    @GetMapping("/param/two") public String two(@RequestParam String a, @RequestParam(defaultValue = "0") int b) { return a + ":" + b; }
    @PostMapping(value = "/form", consumes = "application/x-www-form-urlencoded")
    public String form(@RequestParam String a, @RequestParam int b) { return a + ":" + b; }

    @GetMapping("/hdr") public String hdr(@RequestHeader("X-N") String v) { return v; }
    @GetMapping("/hdr-opt") public String hdrOpt(@RequestHeader(value = "X-N", required = false) String v) { return v == null ? "null" : v; }
    @GetMapping("/hdr-def") public String hdrDef(@RequestHeader(value = "X-N", defaultValue = "d") String v) { return v; }
    @GetMapping("/hdr-int") public int hdrInt(@RequestHeader("X-N") int v) { return v; }
    @GetMapping("/hdr-list") public List<String> hdrList(@RequestHeader("X-N") List<String> v) { return v; }
    @GetMapping("/hdr-name") public String hdrName(@RequestHeader String accept) { return accept; }
    @GetMapping("/ck") public String ck(@CookieValue("sid") String v) { return v; }
    @GetMapping("/ck-opt") public String ckOpt(@CookieValue(value = "sid", required = false) String v) { return v == null ? "null" : v; }
    @GetMapping("/ck-def") public String ckDef(@CookieValue(value = "sid", defaultValue = "anon") String v) { return v; }
}
