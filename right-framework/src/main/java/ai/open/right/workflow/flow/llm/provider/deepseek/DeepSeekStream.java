package ai.open.right.workflow.flow.llm.provider.deepseek;

import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiStreamFunCall;
import com.google.common.collect.ImmutableMap;
import org.apache.commons.collections.CollectionUtils;
import org.apache.commons.collections.MapUtils;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;

public class DeepSeekStream extends OpenAiStreamFunCall {

    public DeepSeekStream(ProviderStreamConfig<OpenAiRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    protected void addReason(Map<String, Object> message, Boolean finished) throws Exception {
        super.addReason(message, finished);
        // WebSearch后的报文已经是模型整合联网搜索结果后生成的最终回答，不需要再额外爬取
        List<Map<String, Object>> annotations = List.class.cast(MapUtils.getObject(message, "annotations"));
        if (!CollectionUtils.isEmpty(annotations)) {
            this.addCitations(annotations);
        }
    }

    @Override
    // DeepSeek 的 reasoning 可按请求配置展示；由 OpenAiStream 负责格式化且不计入正文响应长度。
    protected Boolean shouldPrintReason() throws Exception {
        return this.request.getPrintReason();
    }

    protected void addCitations(List<Map<String, Object>> annotations) throws Exception {
        List<Map<String, Object>> citations = new ArrayList<Map<String, Object>>();
        for (Map<String, Object> annotation : annotations) {
            Map<String, Object> citation = Map.class.cast(MapUtils.getObject(annotation, "url_citation"));
            citations.add(ImmutableMap.of("title", MapUtils.getString(citation, "title"), "citation", MapUtils.getString(citation, "url")));
        }
        // 追加Reasoning
        this.reasoning = this.reasoning != null ? this.reasoning : new StringBuffer();
        this.reasoning.append(JsonUtils.write(citations));
    }
}
