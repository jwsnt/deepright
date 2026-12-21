package ai.open.right.workflow.mcp.client.stdio;

import ai.open.right.workflow.mcp.client.McpIOWriter;
import ai.open.right.workflow.mcp.client.McpRequest;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;

import java.io.BufferedWriter;
import java.io.IOException;

public class McpBufferedWriter implements McpIOWriter {

    protected final BufferedWriter writer;

    public McpBufferedWriter(BufferedWriter writer) {
        this.writer = writer;
    }

    @Override
    public void flush(McpDimension dimension, McpRequest request) throws Exception {
        this.writer.flush();
    }

    @Override
    public void write(String content) throws Exception {
        this.writer.write(content);
    }

    @Override
    public void close() throws IOException {
        this.writer.close();
    }
}
