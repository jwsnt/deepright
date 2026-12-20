package ai.open.right.workflow.flow.llm.provider.kimi;

import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiStreamFunCall;

/** OpenAI 兼容的 Kimi FunCall Stream；reasoning 是否展示由本次请求配置控制。 */
public class KimiStream extends OpenAiStreamFunCall {

    public KimiStream(ProviderStreamConfig<OpenAiRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    // 使用 Kimi 请求的开关覆盖通用 OpenAI 基类的默认关闭策略。
    protected Boolean shouldPrintReason() throws Exception {
        return this.request.getPrintReason();
    }
}
