package probe;

import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.authentication.builders.AuthenticationManagerBuilder;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configurers.FormLoginConfigurer;

public class ReviewUnsupported {
    public void remember(HttpSecurity h) throws Exception { h.rememberMe(Customizer.withDefaults()); }
    public void oidc(HttpSecurity h) throws Exception { h.oauth2Login(Customizer.withDefaults()); }
    public void client(HttpSecurity h) throws Exception { h.oauth2Client(Customizer.withDefaults()); }
    public void bearer(HttpSecurity h) throws Exception { h.oauth2ResourceServer(Customizer.withDefaults()); }
    public void saml(HttpSecurity h) throws Exception { h.saml2Login(Customizer.withDefaults()); }
    public void samlLogout(HttpSecurity h) throws Exception { h.saml2Logout(Customizer.withDefaults()); }
    public void certificate(HttpSecurity h) throws Exception { h.x509(Customizer.withDefaults()); }
    public void containerPrincipal(HttpSecurity h) throws Exception { h.jee(Customizer.withDefaults()); }
    public void ldap(AuthenticationManagerBuilder b) throws Exception { b.ldapAuthentication(); }
    public void concurrent(HttpSecurity h) throws Exception { h.sessionManagement(s -> s.maximumSessions(1)); }
    public void loginPage(FormLoginConfigurer<HttpSecurity> f) { f.loginPage("/form"); }
    public void loginProcessingUrl(FormLoginConfigurer<HttpSecurity> f) { f.loginProcessingUrl("/enter"); }
    public void usernameParameter(FormLoginConfigurer<HttpSecurity> f) { f.usernameParameter("account"); }
    public void passwordParameter(FormLoginConfigurer<HttpSecurity> f) { f.passwordParameter("secret"); }
    public void defaultUrl(FormLoginConfigurer<HttpSecurity> f) { f.defaultSuccessUrl("/home"); }
    public void alwaysDefault(FormLoginConfigurer<HttpSecurity> f) { f.defaultSuccessUrl("/home",true); }
    public void failureUrl(FormLoginConfigurer<HttpSecurity> f) { f.failureUrl("/form?failed"); }
    public void permit(FormLoginConfigurer<HttpSecurity> f) { f.permitAll(); }
}
