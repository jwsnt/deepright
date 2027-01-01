package ai.open.right.workflow.flow.llm.rag.mcp;

import ai.open.right.ObjectBuilder;
import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.flow.llm.config.LLMConfig;
import ai.open.right.workflow.flow.llm.rag.RagConfig;
import ai.open.right.workflow.flow.llm.rag.RagData;
import ai.open.right.workflow.mcp.client.McpClientService;
import ai.open.right.workflow.mcp.client.McpResult;
import ai.open.right.workflow.mcp.client.McpRuntime;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import ai.open.right.workflow.mcp.client.rewrtier.McpRewriteService;
import ai.open.right.workflow.mcp.client.trigger.McpTriggerService;
import org.easymock.EasyMock;
import org.junit.Assert;
import org.junit.Test;

import java.util.LinkedHashMap;
import java.util.Map;

public class RagMcpInstructionsServiceTest {

    @Test
    public void testInstructionsReplacePromptPlaceholderWithoutMcpConfig() throws Exception {
        var query = ObjectBuilder.buildLLMQuery();
        McpRuntime runtime = McpRuntime.builder().build();
        McpDimension dimension = McpDimension.builder().build();
        Map<String, String> instructions = new LinkedHashMap<>();
        instructions.put("server-a", "Use service A");
        instructions.put("server-b", "Use service B");

        McpClientService mcpClientService = EasyMock.createMock(McpClientService.class);
        EasyMock.expect(mcpClientService.instructions(runtime, dimension)).andReturn(instructions);

        McpTriggerService mcpTriggerService = EasyMock.createMock(McpTriggerService.class);
        mcpTriggerService.beforeInstructions(dimension, query);
        EasyMock.expectLastCall();

        McpRewriteService mcpRewriteService = EasyMock.createMock(McpRewriteService.class);
        EasyMock.expect(mcpRewriteService.instructions(
                        EasyMock.eq(dimension),
                        EasyMock.eq(query),
                        EasyMock.<McpResult<Map<String, String>>>anyObject()))
                .andReturn(McpResult.<Map<String, String>>builder().result(instructions).build());

        EasyMock.replay(mcpClientService);
        EasyMock.replay(mcpTriggerService);
        EasyMock.replay(mcpRewriteService);

        RagMcpInstructions service = new RagMcpInstructions() {
            @Override
            protected McpDimension buildMcpDimension(RagConfig config, RagData data) {
                return dimension;
            }

            @Override
            protected McpRuntime buildMcpRuntime(RagConfig config, RagData data) {
                return runtime;
            }
        };
        service.setMcpClientService(mcpClientService);
        service.setMcpTriggerService(mcpTriggerService);
        service.setMcpRewriteService(mcpRewriteService);

        RagConfig ragConfig = new RagConfig();
        ragConfig.setReplace("#instructions");
        RagData ragData = RagData.builder()
                .query(query)
                .config(new LLMConfig())
                .prompt("Available MCP services: #instructions")
                .build();

        service.rag(ragConfig, ragData).run();

        Assert.assertEquals("Available MCP services: " + JsonUtils.write(instructions), ragData.getPrompt());
        EasyMock.verify(mcpClientService);
        EasyMock.verify(mcpTriggerService);
        EasyMock.verify(mcpRewriteService);
    }
}
