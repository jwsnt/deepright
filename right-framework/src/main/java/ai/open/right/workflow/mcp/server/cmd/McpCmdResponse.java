package ai.open.right.workflow.mcp.server.cmd;

import ai.open.right.workflow.mcp.client.McpModern;
import ai.open.right.workflow.mcp.server.McpResponse;
import lombok.Builder;
import lombok.Getter;
import lombok.Setter;
import org.apache.commons.collections.MapUtils;

import java.util.HashMap;
import java.util.Map;

@Setter
@Getter
@Builder
public class McpCmdResponse implements McpResponse {

    protected Map<String, Object> result;

    @Builder.Default
    protected Boolean notifier = false;

    @Builder.Default
    protected Boolean wrap = true;

    // 兼容Modern模式
    public McpResponse bindMeta(Map<String, Object> meta) throws Exception {
        if (!MapUtils.isEmpty(meta)) {
            this.result = this.result != null ? new HashMap<String, Object>(this.result) : new HashMap<String, Object>();
            this.result.put("resultType", "complete");
            this.result.put("cacheScope", "private");
            this.result.putAll(McpModern.SERVER);
            this.result.put("ttlMs", 0);
        }
        return this;
    }
}
