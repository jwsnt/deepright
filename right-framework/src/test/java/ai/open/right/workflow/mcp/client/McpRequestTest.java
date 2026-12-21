package ai.open.right.workflow.mcp.client;

import org.junit.Assert;
import org.junit.Test;

import java.util.HashMap;
import java.util.Map;

public class McpRequestTest {

    @Test
    public void modernAddsMetadataToRequestWithoutParams() {
        McpRequest request = new McpRequest(McpProtocol.PROTOCOL_SERVER_DISCOVER);

        Assert.assertSame(request, request.modern());
        Assert.assertNotNull(request.getParams());
        Assert.assertSame(McpModern.META, request.getParams().get("_meta"));
        Assert.assertEquals(McpModern.VERSION,
                ((Map<String, Object>) request.getParams().get("_meta")).get("io.modelcontextprotocol/protocolVersion"));
    }

    @Test
    public void modernCopiesExistingParamsAndReplacesMetadata() {
        Map<String, Object> params = new HashMap<>();
        params.put("name", "string_length");
        params.put("_meta", "old metadata");
        McpRequest request = new McpRequest(McpProtocol.PROTOCOL_TOOLS_CALL, params);

        request.modern();

        Assert.assertNotSame(params, request.getParams());
        Assert.assertEquals("string_length", request.getParams().get("name"));
        Assert.assertSame(McpModern.META, request.getParams().get("_meta"));
        Assert.assertEquals("old metadata", params.get("_meta"));
    }

    @Test
    public void protocolCanBeMatchedByEnumOrMethodName() {
        McpRequest request = new McpRequest(McpProtocol.PROTOCOL_RESOURCES_READ);

        Assert.assertTrue(request.isProtocol(McpProtocol.PROTOCOL_TOOLS_LIST, McpProtocol.PROTOCOL_RESOURCES_READ));
        Assert.assertFalse(request.isProtocol(McpProtocol.PROTOCOL_TOOLS_LIST));
        Assert.assertTrue(request.isProtocol("tools/list", "resources/read"));
        Assert.assertFalse(request.isProtocol("tools/list"));
        Assert.assertFalse(request.isProtocol(new McpProtocol[0]));
        Assert.assertFalse(request.isProtocol(new String[0]));
    }

    @Test
    public void serverDiscoverIsARequestAndInitializedIsNotification() {
        Assert.assertTrue(new McpRequest(McpProtocol.PROTOCOL_SERVER_DISCOVER).fetchResponse());
        Assert.assertFalse(new McpRequest(McpProtocol.PROTOCOL_INITIALIZED).fetchResponse());
        Assert.assertEquals("server/discover", McpProtocol.PROTOCOL_SERVER_DISCOVER.getName());
    }
}
