package ai.open.right.workflow.flow.llm.provider.qwen;

import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiStreamFunCall;

/** OpenAI 兼容的 Qwen FunCall Stream；reasoning 展示策略由 Qwen 请求设置决定。 */
public class QwenStream extends OpenAiStreamFunCall {

    public QwenStream(ProviderStreamConfig<OpenAiRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    // 覆盖通用 OpenAI 基类默认关闭的策略，仅在 Qwen 请求明确启用时展示。
    protected Boolean shouldPrintReason() throws Exception {
        return this.request.getPrintReason();
    }
}
