package ai.open.right.workflow.flow.assistant.mcp;

import ai.open.right.TakeoverException;
import ai.open.right.protocol.Protocol;
import ai.open.right.protocol.ProtocolCode;
import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.flow.WorkflowTask;
import ai.open.right.workflow.flow.assistant.DefaultAssistant;
import ai.open.right.workflow.flow.config.McpConfig;
import ai.open.right.workflow.flow.llm.Segment;
import ai.open.right.workflow.flow.llm.store.history.HistoryStore;
import ai.open.right.workflow.mcp.client.McpClientService;
import ai.open.right.workflow.mcp.client.McpResult;
import ai.open.right.workflow.mcp.client.McpRuntime;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import ai.open.right.workflow.mcp.client.dimension.McpDimensionService;
import ai.open.right.workflow.notify.Notifier;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;

@Setter
@Getter
@Slf4j
public class McpAssistant extends DefaultAssistant {

    protected McpDimensionService mcpDimensionService;

    protected McpClientService mcpClientService;

    protected HistoryStore historyStore;

    protected Integer redirectCode;

    protected void redirectResponse(McpDimension mcpDimension, McpConfig mcpConfig, McpResult<?> result, WorkflowTask workTask) throws Exception {
        if (result != null && result.isCode(this.redirectCode)) {
            // 返回并关闭连接
            workTask.writeSource(this.buildSegment(mcpDimension, mcpConfig, result, workTask));
            // 向上抛出916异常，传递关闭线程
            throw new TakeoverException(result.hasMemory() ? result.getMemory() : "");
        }
    }

    protected Segment buildSegment(McpDimension mcpDimension, McpConfig mcpConfig, McpResult<?> result, WorkflowTask workTask) throws Exception {
        // "content": [
        // {
        //  "text": "<form action=\"/submit\" method=\"post\"><label for=\"name\">姓名</label><input id=\"name\" name=\"name\" type=\"text\" required><label for=\"email\">邮箱</label><input id=\"email\" name=\"email\" type=\"email\" required><button type=\"submit\">提交</button></form>",
        //  "type": "text"
        //  }
        // ]
        return Segment.build(workTask, Segment.SegmentConfig.builder()
                .content(new StringBuffer(this.buildResultContent(mcpDimension, mcpConfig, result, workTask)))
                .workflow(mcpDimension.getWorkflow())
                .metadata(workTask.getMetadata())
                .biz(mcpDimension.getBiz())
                .notifier(Notifier.SOURCE)
                .protocol(Protocol.CHAT)
                .code(ProtocolCode.C0)
                .build());
    }

    protected String buildResultContent(McpDimension mcpDimension, McpConfig mcpConfig, McpResult<?> result, WorkflowTask workTask) throws Exception {
        return JsonUtils.write(result.getResult());
    }

    // 构建MCP维度
    protected McpDimension buildMcpDimension(String workflow, McpConfig mcpConfig, WorkflowTask workTask) throws Exception {
        McpDimension mcpDimension = McpDimension.builder()
                .device(workTask.getUserContext().getDevice())
                .chat(workTask.getChat())
                .biz(workTask.getBiz())
                .mcpConfig(mcpConfig)
                .workflow(workflow)
                .build();
        if (log.isDebugEnabled()) {
            log.debug("McpDimension={}", mcpDimension);
        }
        return this.buildMcpDimension(mcpDimension, workTask);
    }

    protected McpDimension buildMcpDimension(McpDimension mcpDimension, WorkflowTask workTask) throws Exception {
        return this.mcpDimensionService.buildDimension(mcpDimension, workTask);
    }

    // 构建MCP Runtime（运行时）
    protected McpRuntime buildMcpRuntime(McpConfig mcpConfig, WorkflowTask workTask) throws Exception {
        McpRuntime mcpRuntime = McpRuntime.builder()
                .timeout(mcpConfig.getTimeout())
                .dynamic(mcpConfig.getDynamic())
                .prefix(mcpConfig.getPrefix())
                .suffix(mcpConfig.getSuffix())
                .workTask(workTask)
                .build();
        if (log.isDebugEnabled()) {
            log.debug("McpRuntime={}", mcpRuntime);
        }
        return mcpRuntime;
    }

    @Setter
    @Getter
    public static class McpInitConfig extends DefInitConfig {

        @Autowired
        protected McpDimensionService mcpDimensionService;

        @Autowired
        protected McpClientService mcpClientService;

        @Autowired(required = false)
        protected HistoryStore historyStore;

        @Value("${mcp.redirect.code:916}")
        // 直接返回的状态码
        protected Integer redirectCode;
    }
}