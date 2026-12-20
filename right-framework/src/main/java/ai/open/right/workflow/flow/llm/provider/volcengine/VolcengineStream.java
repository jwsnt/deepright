package ai.open.right.workflow.flow.llm.provider.volcengine;

import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiStreamFunCall;

/** OpenAI 兼容的 Volcengine FunCall Stream；reasoning 是否展示按请求配置处理。 */
public class VolcengineStream extends OpenAiStreamFunCall {

    public VolcengineStream(ProviderStreamConfig<OpenAiRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    // 通过 provider 请求开关选择性展示 reasoning，不改变通用 OpenAI Stream 的默认行为。
    protected Boolean shouldPrintReason() throws Exception {
        return this.request.getPrintReason();
    }
}
