package ai.deepright.llm.provider.kimi;

import ai.deepright.llm.provider.RequestFunCallStore;
import ai.deepright.llm.provider.RequestThinkingUtils;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCallRequest;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCallResponse;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.kimi.KimiStream;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import org.apache.commons.collections.MapUtils;
import org.apache.commons.lang3.StringUtils;

import java.util.Map;

/** 应用侧 Kimi Stream：复用 provider reasoning 策略，同时保留应用的通知和 FunCall 存储逻辑。 */
public class CustomerKimiStream extends KimiStream {

    // 是否推送推理过程
    protected Boolean notifyReason = false;

    public CustomerKimiStream(ProviderStreamConfig<OpenAiRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    // provider 专用父类不包含应用数据库写入规则，这里继续委托给应用的 FunCall 存储服务。
    protected void storeFunCallData(ProviderFunCallRequest request, ProviderFunCallResponse response) throws Exception {
        RequestFunCallStore.shouldStoreFunCallData(this.request, request, response, this.historyStore, this.namesService);
    }

    @Override
    // 子类覆盖
    protected void addReason(Map<String, Object> message, Boolean finished) throws Exception {
        super.addReason(message, finished);
        // 尚未推送且允许推送且已经开始读取模型正文
        if (!this.notifyReason && this.request.getPrintReason() && !StringUtils.isEmpty(MapUtils.getString(message, "content"))) {
            RequestThinkingUtils.notifyMessage(this.notifierService, this.request.getMessage(), this.reasoning);
            this.notifyReason = true;
        }
    }
}
