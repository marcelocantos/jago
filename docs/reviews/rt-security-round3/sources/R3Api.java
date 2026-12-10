// Round-3 review endpoints. Profile r3 only.

package recorder;

import java.util.LinkedHashMap;
import java.util.Map;

import org.springframework.context.annotation.Profile;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.csrf.CsrfToken;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.context.request.ServletWebRequest;

import jakarta.servlet.http.HttpServletResponse;

@RestController
@Profile("r3")
public class R3Api {
    @RequestMapping("/**")
    public String who(ServletWebRequest req, HttpServletResponse response) {
        String uri = req.getRequest().getRequestURI();
        if (uri.equals("/hdr/set")) {
            response.setHeader("X-Frame-Options", "CUSTOM");
        }
        Authentication a = SecurityContextHolder.getContext().getAuthentication();
        return req.getRequest().getMethod() + " " + uri + " " + Api.describe(a);
    }

    @GetMapping("/hdr/cached")
    public ResponseEntity<String> cached() {
        return ResponseEntity.ok().header("Cache-Control", "max-age=60").body("cached-by-handler");
    }
}
