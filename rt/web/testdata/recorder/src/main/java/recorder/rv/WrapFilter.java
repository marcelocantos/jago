// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.rv;

import jakarta.servlet.DispatcherType;
import jakarta.servlet.Filter;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.ServletRequest;
import jakarta.servlet.ServletResponse;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletRequestWrapper;
import jakarta.servlet.http.HttpServletResponse;
import jakarta.servlet.http.HttpServletResponseWrapper;
import java.io.IOException;
import java.util.Collections;
import java.util.Enumeration;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;

/**
 * A filter that wraps both the request and the response, on the
 * request dispatch and on the error dispatch, as servlet filters do.
 * What the wrappers change is observable in the controller and in
 * Boot's error response.
 */
@Configuration
@Profile("wrap")
public class WrapFilter {
    @Bean
    public FilterRegistrationBean<Filter> wrapFilterRegistration() {
        FilterRegistrationBean<Filter> reg = new FilterRegistrationBean<>(new Filter() {
            @Override
            public void doFilter(ServletRequest req, ServletResponse res, FilterChain chain)
                    throws IOException, ServletException {
                HttpServletRequest r = (HttpServletRequest) req;
                HttpServletResponse s = (HttpServletResponse) res;
                boolean error = r.getDispatcherType() == DispatcherType.ERROR;
                if (error) {
                    // What the container's own request says on the error dispatch.
                    s.setHeader("X-Err-Method", r.getMethod());
                    s.setHeader("X-Err-Dispatch", r.getDispatcherType().name());
                    s.setHeader("X-Err-Uri", r.getRequestURI());
                    s.setHeader("X-Err-Orig-Uri", String.valueOf(r.getAttribute("jakarta.servlet.error.request_uri")));
                }
                chain.doFilter(new Request(r, error), new Response(s));
            }
        });
        reg.addUrlPatterns("/*");
        reg.setDispatcherTypes(DispatcherType.REQUEST, DispatcherType.ERROR);
        reg.setOrder(1);
        return reg;
    }

    static final class Request extends HttpServletRequestWrapper {
        private final boolean error;

        Request(HttpServletRequest r, boolean error) {
            super(r);
            this.error = error;
        }

        @Override
        public String getHeader(String name) {
            String v = super.getHeader(name);
            if ("X-Wrap".equalsIgnoreCase(name) && v != null) {
                return "wrapped(" + v + ")";
            }
            return v;
        }

        @Override
        public Enumeration<String> getHeaders(String name) {
            if ("X-Wrap".equalsIgnoreCase(name)) {
                String v = getHeader(name);
                return v == null ? Collections.emptyEnumeration() : Collections.enumeration(Collections.singletonList(v));
            }
            return super.getHeaders(name);
        }

        @Override
        public String getMethod() {
            String override = super.getHeader("X-Method-Override");
            if ("POST".equals(super.getMethod()) && override != null) {
                return override;
            }
            return super.getMethod();
        }

        @Override
        public Object getAttribute(String name) {
            if ("wrapped.attr".equals(name)) {
                return "yes";
            }
            Object v = super.getAttribute(name);
            if (error && "jakarta.servlet.error.message".equals(name) && v != null) {
                return "wrapped:" + v;
            }
            return v;
        }
    }

    static final class Response extends HttpServletResponseWrapper {
        Response(HttpServletResponse s) {
            super(s);
        }

        @Override
        public void setHeader(String name, String value) {
            super.setHeader(name, "X-Out".equalsIgnoreCase(name) ? value + "|w" : value);
        }

        @Override
        public void addHeader(String name, String value) {
            super.addHeader(name, "X-Out".equalsIgnoreCase(name) ? value + "|w" : value);
        }

        @Override
        public void setStatus(int sc) {
            super.setStatus(sc);
            super.setHeader("X-Wrap-Status", Integer.toString(sc));
        }

        @Override
        public void sendError(int sc, String msg) throws IOException {
            super.sendError(sc == 404 ? 410 : sc, msg);
        }

        @Override
        public void sendError(int sc) throws IOException {
            super.sendError(sc == 404 ? 410 : sc);
        }
    }
}
