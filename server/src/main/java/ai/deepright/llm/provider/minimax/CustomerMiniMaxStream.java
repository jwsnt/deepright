package ai.deepright.llm.provider.minimax;

import ai.deepright.llm.provider.RequestFunCallStore;
import ai.deepright.llm.provider.RequestThinkingUtils;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCallRequest;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCallResponse;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.anthropic.AnthropicRequest;
import ai.open.right.workflow.flow.llm.provider.minimax.MiniMaxStream;
import org.apache.commons.lang3.StringUtils;

/** 应用侧 MiniMax Stream：复用 MiniMax reasoning 策略，并维持原有通知与 FunCall 持久化行为。 */
public class CustomerMiniMaxStream extends MiniMaxStream {

    // 是否推送推理过程
    protected Boolean notifyReason = false;

    public CustomerMiniMaxStream(ProviderStreamConfig<AnthropicRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    // 更换 provider 专用父类后仍使用应用自己的 FunCall 存储策略，避免回退到框架默认实现。
    protected void storeFunCallData(ProviderFunCallRequest request, ProviderFunCallResponse response) throws Exception {
        RequestFunCallStore.shouldStoreFunCallData(this.request, request, response, this.historyStore, this.namesService);
    }

    @Override
    protected String addContent(String text, Boolean finished) throws Exception {
        // 三参数重载会绕过此钩子来追加 reasoning 展示文本；首个常规非空内容到达时通知已积累的 reasoning。
        if (!this.notifyReason && this.request.getPrintReason() && !StringUtils.isEmpty(text)) {
            RequestThinkingUtils.notifyMessage(this.notifierService, this.request.getMessage(), this.reasoning);
            this.notifyReason = true;
        }
        return super.addContent(text, finished);
    }
}
