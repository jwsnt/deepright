package ai.open.right.workflow.flow.llm.rag.mcp;

import ai.open.right.protocol.ProtocolCode;
import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.flow.llm.rag.RagCondition;
import ai.open.right.workflow.flow.llm.rag.RagConfig;
import ai.open.right.workflow.flow.llm.rag.RagData;
import ai.open.right.workflow.flow.llm.rag.RagService;
import ai.open.right.workflow.flow.llm.rag.future.RagAtOnce;
import ai.open.right.workflow.flow.llm.rag.future.RagFuture;
import ai.open.right.workflow.mcp.client.McpClientService;
import ai.open.right.workflow.mcp.client.McpResult;
import ai.open.right.workflow.mcp.client.McpRuntime;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import ai.open.right.workflow.mcp.client.dimension.McpDimensionService;
import ai.open.right.workflow.mcp.client.rewrtier.McpRewriteService;
import ai.open.right.workflow.mcp.client.trigger.McpTriggerService;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.BeanUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.util.Map;

@Slf4j
@Setter
@Getter
// 使用MCP Instructions增强内容
public class RagMcpInstructions extends RagCondition implements RagService {

    public static final String RAG_KEY = "rag_mcp_instructions";

    protected McpDimensionService mcpDimensionService;

    protected McpRewriteService mcpRewriteService;

    protected McpTriggerService mcpTriggerService;

    protected McpClientService mcpClientService;

    @Override
    public RagFuture rag(RagConfig ragConfig, RagData ragData) throws Exception {
        if (!this.allowed(ragConfig, ragData)) {
            return RagFuture.NOTHING;
        }
        if (log.isDebugEnabled()) {
            log.debug("Rag mcp start");
        }
        this.update(ragConfig, ragData, this.buildInstructions(ragConfig, ragData));
        return new RagAtOnce(ragConfig);
    }

    protected McpDimension buildMcpDimension(McpDimension mcpDimension, RagData ragData) throws Exception {
        return RagMcpInstructions.this.mcpDimensionService.buildDimension(mcpDimension, ragData.getQuery());
    }

    protected McpDimension buildMcpDimension(RagConfig ragConfig, RagData ragData) throws Exception {
        McpDimension mcpDimension = McpDimension.builder()
                .device(ragData.getQuery().getUserContext().getDevice())
                .workflow(ragData.getQuery().getWorkflow())
                .chat(ragData.getQuery().getChat())
                .biz(ragData.getQuery().getBiz())
                .build();
        return this.buildMcpDimension(mcpDimension, ragData);
    }

    protected McpRuntime buildMcpRuntime(RagConfig ragConfig, RagData ragData) throws Exception {
        return McpRuntime.builder()
                .workTask(ragData.getQuery())
                .build();
    }

    protected String buildInstructions(RagConfig ragConfig, RagData ragData, Map<String, String> instructions) throws Exception {
        return JsonUtils.write(instructions);
    }

    protected String buildInstructions(RagConfig ragConfig, RagData ragData) throws Exception {
        // 触发MCP Instructions
        McpDimension mcpDimension = this.buildMcpDimension(ragConfig, ragData);
        this.mcpTriggerService.beforeInstructions(mcpDimension, ragData.getQuery());
        Map<String, String> instructions = this.mcpClientService.instructions(this.buildMcpRuntime(ragConfig, ragData), mcpDimension);
        instructions = this.mcpRewriteService.instructions(mcpDimension, ragData.getQuery(), McpResult.<Map<String, String>>builder().code(ProtocolCode.C200).result(instructions).build()).getResult();
        return this.buildInstructions(ragConfig, ragData, instructions);
    }

    protected void update(RagConfig ragConfig, RagData ragData, String content) throws Exception {
        RagService.updatePrompt(ragConfig, ragData, ragConfig.getReplace(), content);
    }

    @ConditionalOnProperty(name = "mcp.enable", havingValue = "true", matchIfMissing = false)
    @Configuration
    @Setter
    @Getter
    public static class InitConfig extends ConditionInitConfig {

        @Autowired
        protected McpDimensionService mcpDimensionService;

        @Autowired
        protected McpRewriteService mcpRewriteService;

        @Autowired
        protected McpTriggerService mcpTriggerService;

        @Autowired
        protected McpClientService mcpClientService;

        @Bean(RagMcpInstructions.RAG_KEY)
        @ConditionalOnMissingBean(name = RagMcpInstructions.RAG_KEY)
        public RagMcpInstructions ragMcpInstructions() throws Exception {
            RagMcpInstructions ragMcpInstructions = new RagMcpInstructions();
            BeanUtils.copyProperties(this, ragMcpInstructions);
            log.info("RagMcpInstructions inited");
            return ragMcpInstructions;
        }
    }
}
