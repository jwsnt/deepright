package ai.open.right.workflow.mcp.client.stdio;

import ai.open.right.workflow.mcp.client.McpProtocol;
import ai.open.right.workflow.mcp.client.McpRequest;
import org.junit.Assert;
import org.junit.Test;

import java.io.BufferedWriter;
import java.io.StringWriter;

public class McpBufferedWriterTest {

    @Test
    public void writeAndFlushForwardToBufferedWriter() throws Exception {
        StringWriter content = new StringWriter();
        McpBufferedWriter writer = new McpBufferedWriter(new BufferedWriter(content));

        writer.write("request");
        writer.flush(null, new McpRequest(McpProtocol.PROTOCOL_TOOLS_LIST));

        Assert.assertEquals("request", content.toString());
        writer.close();
    }
}
