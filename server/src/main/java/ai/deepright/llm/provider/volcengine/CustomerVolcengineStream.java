package ai.deepright.llm.provider.volcengine;

import ai.deepright.llm.provider.RequestThinkingUtils;
import ai.deepright.llm.provider.openai.CustomerOpenAiStreamFunCall;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import org.apache.commons.collections.MapUtils;
import org.apache.commons.lang3.StringUtils;

import java.util.Map;

public class CustomerVolcengineStream extends CustomerOpenAiStreamFunCall {

    // 是否推送推理过程
    protected Boolean notifyReason = false;

    public CustomerVolcengineStream(ProviderStreamConfig<OpenAiRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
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
