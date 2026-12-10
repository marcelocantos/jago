package review;

import java.io.PrintWriter;
import java.lang.reflect.*;
import java.util.*;
import javax.websocket.server.ServerEndpointConfig;
import org.apache.tomcat.websocket.pojo.PojoMethodMapping;
import org.apache.tomcat.websocket.server.WsServerContainer;
import org.springframework.web.context.WebApplicationContext;

/** Inspect the mapping installed by the real exporter after context refresh. */
public class WebSocketWitness {
    public static void read(WebApplicationContext ctx, PrintWriter out) {
        try {
            WsServerContainer container = (WsServerContainer) ctx.getServletContext()
                .getAttribute("javax.websocket.server.ServerContainer");
            Object mapping = container.findMapping("/webSocket/review");
            Method config = mapping.getClass().getDeclaredMethod("getConfig");
            config.setAccessible(true);
            ServerEndpointConfig endpoint = (ServerEndpointConfig) config.invoke(mapping);
            String prefix = "OBS\twebsocket\t" + endpoint.getEndpointClass().getName() + "\t" + endpoint.getPath() + "\t";
            for (Object value : endpoint.getUserProperties().values()) {
                if (!(value instanceof PojoMethodMapping)) continue;
                PojoMethodMapping pojo = (PojoMethodMapping) value;
                for (Method m : Arrays.asList(pojo.getOnOpen(), pojo.getOnClose(), pojo.getOnError()))
                    out.println(prefix + m.getName());
                Field messages = pojo.getClass().getDeclaredField("onMessage");
                messages.setAccessible(true);
                for (Object handler : (List<?>) messages.get(pojo)) {
                    Field m = handler.getClass().getDeclaredField("m");
                    m.setAccessible(true);
                    out.println(prefix + ((Method)m.get(handler)).getName());
                }
            }
        } catch (ReflectiveOperationException e) { throw new IllegalStateException(e); }
    }
}
