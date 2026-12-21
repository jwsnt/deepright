package ai.open.right.workflow.mcp.client.stream;

import ai.open.right.workflow.mcp.client.McpModern;
import ai.open.right.workflow.mcp.client.McpProtocol;
import ai.open.right.workflow.mcp.client.McpRequest;
import org.apache.http.client.methods.HttpPost;
import org.junit.Assert;
import org.junit.Test;

import java.util.Collections;

public class McpModernHandlerTest {

    @Test
    public void toolsCallAddsModernMethodAndNameHeaders() {
        assertModernHeaders(new McpRequest(McpProtocol.PROTOCOL_TOOLS_CALL,
                Collections.singletonMap("name", "string_length")), "tools/call", "string_length");
    }

    @Test
    public void promptGetUsesNameHeader() {
        assertModernHeaders(new McpRequest(McpProtocol.PROTOCOL_PROMPTS_GET,
                Collections.singletonMap("name", "summary")), "prompts/get", "summary");
    }

    @Test
    public void resourceReadUsesUriAsNameHeader() {
        assertModernHeaders(new McpRequest(McpProtocol.PROTOCOL_RESOURCES_READ,
                Collections.singletonMap("uri", "file:///schema")), "resources/read", "file:///schema");
    }

    @Test
    public void otherMethodsHaveNoNameHeader() {
        HttpPost post = headersFor(new McpRequest(McpProtocol.PROTOCOL_TOOLS_LIST));

        Assert.assertEquals("tools/list", post.getFirstHeader("Mcp-Method").getValue());
        Assert.assertNull(post.getFirstHeader("Mcp-Name"));
    }

    private void assertModernHeaders(McpRequest request, String method, String name) {
        HttpPost post = headersFor(request);

        Assert.assertEquals(McpModern.VERSION, post.getFirstHeader("MCP-Protocol-Version").getValue());
        Assert.assertEquals(method, post.getFirstHeader("Mcp-Method").getValue());
        Assert.assertEquals(name, post.getFirstHeader("Mcp-Name").getValue());
    }

    private HttpPost headersFor(McpRequest request) {
        HttpPost post = new HttpPost("http://localhost/mcp");
        new McpModernHandler(null, null, "http://localhost/mcp").additionalHeaders(null, request, post);
        return post;
    }
}
