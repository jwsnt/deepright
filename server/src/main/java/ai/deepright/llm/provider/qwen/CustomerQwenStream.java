package ai.deepright.llm.provider.qwen;

import ai.deepright.llm.provider.RequestFunCallStore;
import ai.deepright.llm.provider.RequestThinkingUtils;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCallRequest;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCallResponse;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.qwen.QwenStream;
import org.apache.commons.collections.MapUtils;
import org.apache.commons.lang3.StringUtils;

import java.util.Map;

/** 应用侧 Qwen Stream：复用 provider 的 reasoning 开关，并保留应用的通知与 FunCall 存储逻辑。 */
public class CustomerQwenStream extends QwenStream {

    // 是否推送推理过程
    protected Boolean notifyReason = false;

    public CustomerQwenStream(ProviderStreamConfig<OpenAiRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    // provider 专用父类只处理协议行为；应用的 FunCall 记忆仍由本服务持久化。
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
