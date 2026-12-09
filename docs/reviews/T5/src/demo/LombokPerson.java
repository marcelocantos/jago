package demo;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;

// @AllArgsConstructor is what lets @Builder call a constructor that covers
// the non-final field. The four annotations named in the review are the
// ones under test.
@Data
@Builder
@Slf4j
@RequiredArgsConstructor
@AllArgsConstructor
public class LombokPerson {
    private final String name;
    private int age;

    public void ping() {
        log.info("hi {}", name);
    }
}
