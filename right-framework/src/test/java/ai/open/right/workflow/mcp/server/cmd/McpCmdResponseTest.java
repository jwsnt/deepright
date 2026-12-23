package ai.open.right.workflow.mcp.server.cmd;

import org.junit.Assert;
import org.junit.Test;

import java.util.HashMap;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.*;

public class McpCmdResponseTest {

    @Test
    public void test() {
        Map<String, Object> map = new HashMap<>();
        McpCmdResponse mcpCmdResponse = McpCmdResponse.builder()
                .result(map)
                .notifier(true)
                .wrap(false)
                .build();
        Assert.assertEquals(map, mcpCmdResponse.getResult());
        Assert.assertTrue(mcpCmdResponse.getNotifier());
        Assert.assertFalse(mcpCmdResponse.getWrap());
        Map<String, Object> map2 = new HashMap<>();
        mcpCmdResponse.setResult(map2);
        mcpCmdResponse.setNotifier(false);
        mcpCmdResponse.setWrap(true);
        Assert.assertFalse(mcpCmdResponse.getNotifier());
        Assert.assertTrue(mcpCmdResponse.getWrap());
    }

    @Test
    public void bindMetaWithMetadataAddsModernEnvelopeWithoutMutatingOriginalMap() throws Exception {
        Map<String, Object> original = new HashMap<>();
        original.put("payload", "value");
        McpCmdResponse response = McpCmdResponse.builder().result(original).build();

        org.junit.jupiter.api.Assertions.assertSame(response, response.bindMeta(Map.of("progressToken", 7)));
        assertNotSame(original, response.getResult());
        assertEquals("value", response.getResult().get("payload"));
        assertEquals("complete", response.getResult().get("resultType"));
        assertEquals("private", response.getResult().get("cacheScope"));
        assertEquals(0, response.getResult().get("ttlMs"));
        assertNotNull(response.getResult().get("_meta"));
        assertEquals(Map.of("payload", "value"), original);
    }

    @Test
    public void bindMetaWithoutMetadataLeavesResultUntouchedAndCreatesEmptyResultWhenNeeded() throws Exception {
        Map<String, Object> original = new HashMap<>();
        original.put("payload", "value");
        McpCmdResponse response = McpCmdResponse.builder().result(original).build();
        response.bindMeta(null);
        assertSame(original, response.getResult());

        McpCmdResponse emptyResponse = McpCmdResponse.builder().result(null).build();
        emptyResponse.bindMeta(Map.of("experimental", true));
        assertEquals("complete", emptyResponse.getResult().get("resultType"));
        assertEquals("private", emptyResponse.getResult().get("cacheScope"));
        assertEquals(0, emptyResponse.getResult().get("ttlMs"));
    }
}
