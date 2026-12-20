package ai.deepright.llm.provider.bigmodel;

import ai.deepright.llm.provider.RequestFunCallStore;
import ai.deepright.llm.provider.RequestThinkingUtils;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCallRequest;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCallResponse;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.bigmodel.BigModelStream;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import org.apache.commons.collections.MapUtils;
import org.apache.commons.lang3.StringUtils;

import java.util.Map;

/** 应用侧 BigModel Stream：继承 provider 的 reasoning 策略，并保留应用自定义的 FunCall 持久化。 */
public class CustomerBigModelStream extends BigModelStream {

    // 是否推送推理过程
    protected Boolean notifyReason = false;

    public CustomerBigModelStream(ProviderStreamConfig<OpenAiRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    // 更换为 right-framework 的 provider 专用父类后，显式保留应用原有的 FunCall 记忆落库策略。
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
