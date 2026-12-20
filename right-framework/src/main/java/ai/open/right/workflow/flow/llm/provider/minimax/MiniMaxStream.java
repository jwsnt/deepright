package ai.open.right.workflow.flow.llm.provider.minimax;

import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.anthropic.AnthropicRequest;
import ai.open.right.workflow.flow.llm.provider.anthropic.AnthropicStream;

/** Anthropic 消息格式的 MiniMax Stream；与标准 Anthropic Stream 分开配置 reasoning 展示行为。 */
public class MiniMaxStream extends AnthropicStream {

    public MiniMaxStream(ProviderStreamConfig<AnthropicRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    // MiniMax 可按请求开关显示 reasoning，基类仍负责格式化且不计入正文长度。
    protected Boolean shouldPrintReason() throws Exception {
        return this.request.getPrintReason();
    }
}
