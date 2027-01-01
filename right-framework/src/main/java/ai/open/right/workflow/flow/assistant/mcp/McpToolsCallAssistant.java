package ai.open.right.workflow.flow.assistant.mcp;

import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.flow.WorkflowTask;
import ai.open.right.workflow.flow.config.McpConfig;
import ai.open.right.workflow.flow.config.WorkflowConfig;
import ai.open.right.workflow.flow.config.WorkflowConfigService;
import ai.open.right.workflow.mcp.client.McpResult;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import ai.open.right.workflow.mcp.client.rewrtier.McpRewriteService;
import ai.open.right.workflow.mcp.client.trigger.McpTriggerService;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.collections.CollectionUtils;
import org.apache.commons.collections.MapUtils;
import org.apache.commons.lang3.StringUtils;
import org.springframework.beans.BeanUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.util.Assert;

import java.util.List;
import java.util.Map;

@Slf4j
@Setter
@Getter
// Mcp Tools Call协议的Assistant
public class McpToolsCallAssistant extends McpAssistant {

    public static final String WORKFLOW_NAME = "def-mcpToolsCall";

    // 用于二次查找配置
    protected WorkflowConfigService workflowConfigService;

    // MCP响应重写（请求后）
    protected McpRewriteService mcpRewriteService;

    // MCP触发监听（请求前）
    protected McpTriggerService mcpTriggerService;

    public void execute(WorkflowConfig workflowConfig, WorkflowTask workTask) throws Exception {
        Map<String, Object> mcpContent = workTask.getObjectQuery(Map.class);
        McpConfig mcpConfig = workflowConfig.getMcpConfig();
        McpResult<List<Map<String, Object>>> result = null;
        McpDimension mcpDimension = null;
        if (mcpConfig != null) {
            mcpDimension = this.buildMcpDimension(workTask.getWorkflow(), mcpConfig, workTask);
            // MCP触发监听（请求前）
            this.mcpTriggerService.beforeToolsCall(mcpDimension, mcpContent, workTask);
            result = this.mcpClientService.toolsCall(mcpDimension.getClient(), mcpDimension.getName(), mcpContent, mcpDimension);
            // MCP响应重写（请求后）
            result = this.mcpRewriteService.toolsCall(mcpDimension, mcpContent, workTask, result);
        } else {
            // 使用上游（Upstream）获取McpConfig并创建McpDimension
            mcpConfig = this.workflowConfigService.config(workTask, workTask.getUpstream()).getMcpConfig();
            mcpDimension = this.buildMcpDimension(workTask.getUpstream(), mcpConfig, workTask);
            // MCP触发监听（请求前）
            this.mcpTriggerService.beforeToolsCall(mcpDimension, mcpContent, workTask);
            result = this.mcpClientService.toolsCall(mcpDimension.getClient(), mcpDimension.getName(), mcpContent, mcpDimension);
            // MCP响应重写（请求后）
            result = this.mcpRewriteService.toolsCall(mcpDimension, mcpContent, workTask, result);
        }
        Assert.notEmpty(result.getResult(), "Mcp tools call result can not be empty: " + result);
        super.redirectResponse(mcpDimension, mcpConfig, result, workTask);
        this.chainOr2Endpoint(workflowConfig, workTask, JsonUtils.write(this.result(workflowConfig, workTask, result)));
    }

    @Override
    protected String buildResultContent(McpDimension mcpDimension, McpConfig mcpConfig, McpResult<?> result, WorkflowTask workTask) throws Exception {
        List<Map<String, Object>> content = List.class.cast(result.getResult());
        // 仅一个元素且类型为Text是提取内容
        if (CollectionUtils.size(content) == 1 && StringUtils.equalsIgnoreCase(MapUtils.getString(content.getFirst(), "type"), "text")) {
            return MapUtils.getString(content.getFirst(), "text");
        } else {
            return JsonUtils.write(content);
        }
    }

    protected Object result(WorkflowConfig workflowConfig, WorkflowTask workTask, McpResult<List<Map<String, Object>>> result) throws Exception {
        return result.getResult();
    }

    @ConditionalOnProperty(name = "mcp.enable", havingValue = "true", matchIfMissing = false)
    @Configuration
    @Setter
    @Getter
    public static class InitConfig extends McpInitConfig {

        @Autowired
        protected WorkflowConfigService workflowConfigService;

        @Autowired
        protected McpRewriteService mcpRewriteService;

        @Autowired
        protected McpTriggerService mcpTriggerService;

        @Bean(McpToolsCallAssistant.WORKFLOW_NAME)
        @ConditionalOnMissingBean(name = McpToolsCallAssistant.WORKFLOW_NAME)
        public McpToolsCallAssistant mcpToolsCallAssistant() throws Exception {
            McpToolsCallAssistant mcpToolsCallAssistant = new McpToolsCallAssistant();
            BeanUtils.copyProperties(this, mcpToolsCallAssistant);
            log.info("McpToolsCallAssistant inited");
            return mcpToolsCallAssistant;
        }
    }
}

