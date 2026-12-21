package ai.open.right.workflow.mcp.client;

import com.google.common.collect.ImmutableMap;
import lombok.extern.slf4j.Slf4j;

import java.util.HashMap;
import java.util.Map;

@Slf4j
public class McpModern{

    protected static final Map<String, Object> INITIAL = new HashMap<String, Object>();

    protected static final Map<String, Object> META = new HashMap<String, Object>();

    public static final String VERSION = "2026-07-28";

    static {
        McpModern.META.put("io.modelcontextprotocol/clientInfo", ImmutableMap.<String, String>builder().put("version", "1.0.0").put("name", "right").build());
        McpModern.META.put("io.modelcontextprotocol/clientCapabilities", ImmutableMap.<String, String>builder().build());
        McpModern.META.put("io.modelcontextprotocol/protocolVersion", McpModern.VERSION);
        McpModern.INITIAL.put("_meta", McpModern.META);
    }
}
