package ai.open.right.workflow.mcp.client;

import org.junit.Assert;
import org.junit.Test;

import java.util.Date;
import java.util.HashMap;
import java.util.Map;

public class McpResultTest {

    @Test
    public void testString() {
        McpResult result = new McpResult();
        result.setResult("OK YES");
        result.setClient("CLIENT");
        result.setName("RESULT");
        Assert.assertEquals("McpResult(memory=null, client=CLIENT, name=RESULT, code=null, result=OK YES)", result.toString());
    }

    @Test
    public void readsCodeAndMemoryFromResponseMeta() {
        Map<String, Object> meta = new HashMap<>();
        meta.put("right/code", 916);
        meta.put("right/memory", "remember this");
        Map<String, Object> response = new HashMap<>();
        response.put("_meta", meta);

        McpResult<?> result = new McpResult<>(response);

        Assert.assertEquals(Integer.valueOf(916), result.getCode());
        Assert.assertEquals("remember this", result.getMemory());
        Assert.assertTrue(result.hasMemory());
        Assert.assertTrue(result.isCode(916));
        Assert.assertFalse(result.isCode(915));
    }

    @Test
    public void missingOrEmptyMetaLeavesOptionalValuesUnset() {
        Assert.assertNull(new McpResult<>(null).getCode());
        Assert.assertNull(new McpResult<>(null).getMemory());
        Assert.assertFalse(new McpResult<>(null).isCode(null));

        Map<String, Object> response = new HashMap<>();
        response.put("_meta", new HashMap<>());
        McpResult<?> result = new McpResult<>(response);
        Assert.assertNull(result.getCode());
        Assert.assertNull(result.getMemory());
        Assert.assertFalse(result.hasMemory());
        Assert.assertFalse(result.isCode(916));
    }

    @Test
    public void emptyMemoryIsNotRecommendedMemory() {
        Map<String, Object> meta = new HashMap<>();
        meta.put("right/code", 916);
        meta.put("right/memory", "");
        McpResult<?> result = new McpResult<>(Map.of("_meta", meta));

        Assert.assertTrue(result.isCode(916));
        Assert.assertFalse(result.hasMemory());
    }
}
