package ai.open.right.workflow.mcp.client;

import ai.open.right.WorkflowException;
import org.junit.Assert;
import org.junit.Test;

import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.Map;

public class McpResponseTest {

    @Test
    public void acceptsMatchingIdAndSuccessfulResult() throws Exception {
        McpResponse response = new McpResponse();
        response.setId("request-1");
        response.setResult(Collections.singletonMap("ok", true));

        Assert.assertSame(response, response.check("request-1"));
        Assert.assertEquals(Collections.singletonMap("ok", true), response.getResult());
    }

    @Test
    public void acceptsNullOrNonMapResult() throws Exception {
        McpResponse withoutResult = new McpResponse();
        withoutResult.setId("request-1");
        Assert.assertSame(withoutResult, withoutResult.check("request-1"));

        McpResponse scalarResult = new McpResponse();
        scalarResult.setId("request-2");
        scalarResult.setResult("scalar result");
        Assert.assertSame(scalarResult, scalarResult.check("request-2"));
    }

    @Test
    public void comparesIdsWithoutCaseSensitivity() throws Exception {
        McpResponse response = new McpResponse();
        response.setId("REQUEST-1");

        Assert.assertSame(response, response.check("request-1", false));
    }

    @Test
    public void rejectsMismatchedIds() throws Exception {
        McpResponse response = new McpResponse();
        response.setId("response-1");

        try {
            response.check("request-1");
            Assert.fail("expected an id mismatch error");
        } catch (WorkflowException e) {
            Assert.assertTrue(e.getMessage().contains("response-1/request-1"));
        }
    }

    @Test
    public void ignoresResultErrorWhenInterruptIsFalse() throws Exception {
        McpResponse response = new McpResponse();
        response.setId("request-1");
        response.setResult(toolError("tool failed"));

        Assert.assertSame(response, response.check("request-1", false));
    }

    @Test
    public void throwsToolErrorWhenInterruptIsTrue() throws Exception {
        McpResponse response = new McpResponse();
        response.setId("request-1");
        response.setResult(toolError("tool failed"));

        try {
            response.check("request-1", true);
            Assert.fail("expected the tool error");
        } catch (WorkflowException e) {
            Assert.assertEquals("tool failed", e.getMessage());
        }
    }

    @Test
    public void toolErrorWithNoContentHasEmptyMessage() throws Exception {
        McpResponse response = new McpResponse();
        response.setId("request-1");
        Map<String, Object> result = new HashMap<>();
        result.put("isError", true);
        result.put("content", Collections.emptyList());
        response.setResult(result);

        try {
            response.check("request-1", true);
            Assert.fail("expected the tool error");
        } catch (WorkflowException e) {
            Assert.assertEquals("", e.getMessage());
        }
    }

    @Test
    public void throwsJsonRpcTopLevelError() throws Exception {
        McpResponse response = new McpResponse();
        response.setId("request-1");
        Map<String, Object> error = new HashMap<>();
        error.put("code", -32601);
        error.put("message", "Method not found");
        error.put("data", Collections.singletonMap("method", "tools/list"));
        response.setError(error);

        try {
            response.check("request-1");
            Assert.fail("expected the JSON-RPC error");
        } catch (WorkflowException e) {
            Assert.assertEquals("MCP response error={Method not found}, code={-32601}", e.getMessage());
        }
    }

    @Test
    public void ignoresNonMapTopLevelError() throws Exception {
        McpResponse response = new McpResponse();
        response.setId("request-1");
        response.setError("unexpected error representation");

        Assert.assertSame(response, response.check("request-1"));
    }

    private Map<String, Object> toolError(String message) {
        Map<String, Object> content = new HashMap<>();
        content.put("type", "text");
        content.put("text", message);
        Map<String, Object> result = new HashMap<>();
        result.put("isError", true);
        result.put("content", Arrays.asList(content));
        return result;
    }
}
