package ai.open.right.workflow.mcp.client;

import com.google.common.collect.ImmutableMap;
import lombok.extern.slf4j.Slf4j;

import java.util.HashMap;
import java.util.Map;

@Slf4j
public class McpModern {

    public static final Map<String, Object> INITIAL = new HashMap<String, Object>();

    public static final Map<String, Object> SERVER = new HashMap<String, Object>();

    public static final Map<String, Object> META = new HashMap<String, Object>();

    public static final String VERSION = "2026-07-28";

    static {
        Map<String, Object> clientInfo = ImmutableMap.of("version", "1.0.0", "name", "right");
        McpModern.SERVER.put("_meta", ImmutableMap.of("io.modelcontextprotocol/serverInfo", clientInfo));
        McpModern.META.put("io.modelcontextprotocol/clientCapabilities", ImmutableMap.<String, String>builder().build());
        McpModern.META.put("io.modelcontextprotocol/protocolVersion", McpModern.VERSION);
        McpModern.META.put("io.modelcontextprotocol/clientInfo", clientInfo);
        McpModern.INITIAL.put("_meta", McpModern.META);
    }
}
