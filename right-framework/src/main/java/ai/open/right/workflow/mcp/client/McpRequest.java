package ai.open.right.workflow.mcp.client;

import com.fasterxml.jackson.annotation.JsonIgnore;
import lombok.Getter;
import org.apache.commons.lang3.StringUtils;

import java.util.HashMap;
import java.util.Map;

@Getter
public class McpRequest {

    protected final String jsonrpc = "2.0";

    @JsonIgnore
    protected final McpProtocol protocol;

    protected final String method;

    protected Map<String, Object> params;

    protected String id;

    public McpRequest(McpProtocol protocol, Map<String, Object> params) {
        this.method = (this.protocol = protocol).getName();
        if (this.protocol.isRequest()) {
            this.id = String.valueOf(System.currentTimeMillis());
        }
        this.params = params;
    }

    public McpRequest(McpProtocol protocol) {
        this(protocol, null);
    }

    // 切换Modern协议
    public McpRequest modern() {
        this.params = this.params != null ? new HashMap<String, Object>(this.params) : new HashMap<String, Object>();
        this.params.put("_meta", McpModern.META);
        return this;
    }

    public Boolean isProtocol(McpProtocol... protocol) {
        for (McpProtocol p : protocol) {
            if (this.protocol.equals(p)) {
                return true;
            }
        }
        return false;
    }

    public Boolean isProtocol(String... protocol) {
        for (String p : protocol) {
            if (StringUtils.equals(this.protocol.getName(), p)) {
                return true;
            }
        }
        return false;
    }

    public Boolean fetchResponse() {
        return this.protocol.isRequest();
    }
}
