package ai.open.right.workflow.mcp.client;

import org.junit.jupiter.api.Test;

import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertEquals;

class McpModernTest {

    @Test
    void declaresLatestProtocolVersionAndClientAndServerMetadata() {
        assertEquals("2026-07-28", McpModern.VERSION);
        assertEquals("2026-07-28", McpModern.META.get("io.modelcontextprotocol/protocolVersion"));
        Map<String, Object> client = Map.class.cast(McpModern.META.get("io.modelcontextprotocol/clientInfo"));
        Map<String, Object> serverMeta = Map.class.cast(McpModern.SERVER.get("_meta"));
        Map<String, Object> server = Map.class.cast(serverMeta.get("io.modelcontextprotocol/serverInfo"));
        assertEquals("right", client.get("name"));
        assertEquals("1.0.0", client.get("version"));
        assertEquals(client, server);
        assertEquals(McpModern.META, McpModern.INITIAL.get("_meta"));
    }
}
