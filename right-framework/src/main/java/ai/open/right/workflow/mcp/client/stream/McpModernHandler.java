package ai.open.right.workflow.mcp.client.stream;

import ai.open.right.workflow.mcp.client.McpModern;
import ai.open.right.workflow.mcp.client.McpProtocol;
import ai.open.right.workflow.mcp.client.McpRequest;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.collections.MapUtils;
import org.apache.http.client.methods.HttpPost;
import org.apache.http.impl.nio.client.CloseableHttpAsyncClient;

import java.util.Map;

@Slf4j
public class McpModernHandler extends McpStreamHandler {

    public McpModernHandler(CloseableHttpAsyncClient client, Map<String, String> headers, String http) {
        super(client, headers, http);
    }

    // 附加Header
    @Override
    protected void additionalHeaders(McpDimension dimension, McpRequest request, HttpPost post) {
        super.additionalHeaders(dimension, request, post);
        // 覆盖MCP-Protocol-Version
        post.setHeader("MCP-Protocol-Version", McpModern.VERSION);
        post.setHeader("Mcp-Method", request.getProtocol().getName());
        if (request.isProtocol(McpProtocol.PROTOCOL_RESOURCES_READ, McpProtocol.PROTOCOL_PROMPTS_GET, McpProtocol.PROTOCOL_TOOLS_CALL)) {
            // tools/call、resources/read、prompts/get要带 Mcp-Name：
            // tools/call、prompts/get 取 params.name
            // resources/read 取 params.uri
            post.setHeader("Mcp-Name", MapUtils.getString(request.getParams(), request.isProtocol(McpProtocol.PROTOCOL_PROMPTS_GET, McpProtocol.PROTOCOL_TOOLS_CALL) ? "name" : "uri"));
            post.setHeader("Mcp-Method", request.getProtocol().getName());
        }
    }
}
