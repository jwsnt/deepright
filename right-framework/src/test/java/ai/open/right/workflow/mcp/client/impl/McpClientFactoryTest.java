package ai.open.right.workflow.mcp.client.impl;

import org.junit.Assert;
import org.junit.Test;

import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

public class McpClientFactoryTest {

    @Test
    public void defaultsToModernAndUsesUrlFallback() {
        Map<String, Object> config = new HashMap<>();
        config.put("url", "http://localhost/mcp");
        config.put("args", Collections.emptyList());
        McpClientServiceImpl.McpClientFactory factory = new McpClientServiceImpl.McpClientFactory(null, "server", config);

        Assert.assertTrue(factory.modern);
        Assert.assertEquals("http://localhost/mcp", factory.url);
        Assert.assertNull(factory.args);
    }

    @Test
    public void honorsExplicitLegacyModeAndReadsConfiguredProperties() {
        Map<String, Object> headers = Collections.singletonMap("Authorization", "Bearer token");
        Map<String, Object> env = Collections.singletonMap("KEY", "VALUE");
        Map<String, Object> config = new HashMap<>();
        config.put("baseUrl", "http://localhost/base");
        config.put("url", "http://localhost/fallback");
        config.put("modern", false);
        config.put("args", List.of("--flag", "value"));
        config.put("command", "command");
        config.put("headers", headers);
        config.put("type", "stream");
        config.put("env", env);
        McpClientServiceImpl.McpClientFactory factory = new McpClientServiceImpl.McpClientFactory(null, "server", config);

        Assert.assertFalse(factory.modern);
        Assert.assertEquals("http://localhost/base", factory.url);
        Assert.assertArrayEquals(new String[]{"--flag", "value"}, factory.args);
        Assert.assertEquals("command", factory.command);
        Assert.assertEquals(headers, factory.headers);
        Assert.assertEquals("stream", factory.type);
        Assert.assertEquals(env, factory.env);
    }
}
