package ai.open.right.workflow.mcp.client;

import lombok.*;
import org.apache.commons.collections.MapUtils;
import org.apache.commons.lang3.StringUtils;
import org.checkerframework.checker.units.qual.A;

import java.util.Map;

@Setter
@Getter
@ToString
@AllArgsConstructor
@Builder
public class McpResult<T> {

    // 用于记忆的内容（可选）
    protected String memory;

    protected String client;

    protected String name;

    // 响应码（可选）
    protected Integer code;

    protected T result;

    // {
    //  "jsonrpc": "2.0",
    //  "id": ,
    //  "result": {
    //    "_meta": { "right/code": 0, "right/memory": "" },
    //  }
    //}
    public McpResult(Map<String, Object> response) {
        Map<String, Object> meta = MapUtils.getMap(response, "_meta");
        if (!MapUtils.isEmpty(meta)) {
            this.memory = MapUtils.getString(meta, "right/memory");
            this.code = MapUtils.getInteger(meta, "right/code");
        }
    }

    public McpResult() {
    }

    public Boolean hasMemory() {
        return !StringUtils.isEmpty(this.memory);
    }

    public Boolean isCode(Integer code) {
        return code != null && code.equals(this.code);
    }
}
