package ai.deepright.llm.provider.minimax;

import ai.deepright.llm.provider.RequestThinkingUtils;
import ai.deepright.llm.provider.anthropic.CustomerAnthropicStream;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.anthropic.AnthropicRequest;
import org.apache.commons.lang3.StringUtils;

public class CustomerMiniMaxStream extends CustomerAnthropicStream {

    // 是否推送推理过程
    protected Boolean notifyReason = false;

    public CustomerMiniMaxStream(ProviderStreamConfig<AnthropicRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    protected String addContent(String text, Boolean finished) throws Exception {
        // 尚未推送且允许推送且已经开始读取模型正文
        if (!this.notifyReason && this.request.getPrintReason() && !StringUtils.isEmpty(text)) {
            RequestThinkingUtils.notifyMessage(this.notifierService, this.request.getMessage(), this.reasoning);
            this.notifyReason = true;
        }
        return super.addContent(text, finished);
    }
}
