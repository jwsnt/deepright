package ai.open.right.integration.impl;

import ai.open.right.TakeoverException;
import ai.open.right.context.RedirectContext;
import ai.open.right.context.UserContext;
import ai.open.right.integration.RightConfig;
import ai.open.right.integration.RightService;
import ai.open.right.protocol.Protocol;
import ai.open.right.trace.TraceService;
import ai.open.right.workflow.flow.Workflow;
import ai.open.right.workflow.flow.WorkflowTask;
import ai.open.right.workflow.flow.WorkflowWatcher;
import ai.open.right.workflow.flow.llm.Segment;
import ai.open.right.workflow.flow.llm.provider.ProviderRequestService;
import ai.open.right.workflow.flow.llm.store.history.History;
import ai.open.right.workflow.flow.media.MediaContext;
import ai.open.right.workflow.sync.SyncWriteBack;
import com.fasterxml.jackson.annotation.JsonIgnore;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.collections.MapUtils;
import org.apache.commons.lang3.StringUtils;
import org.springframework.beans.BeanUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.util.Assert;
import org.springframework.util.CollectionUtils;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;

@Setter
@Getter
@Slf4j
public class RightServiceImpl implements RightService {

    protected TraceService traceService;

    protected Workflow workflow;

    protected Integer timeout;

    @Override
    public SyncWriteBack get(RightConfig rightConfig) throws Exception {
        rightConfig.setTrace(this.traceService.getTrace(rightConfig.getTrace()));
        RightTask rightTask = this.buildWorkTask(rightConfig);
        this.workflow.async(this.buildMetadata(rightTask));
        return rightTask;
    }

    protected RightTask buildMetadata(RightTask rightTask) throws Exception {
        return rightTask;
    }

    protected RightTask buildWorkTask(RightConfig rightConfig) throws Exception {
        RightTask rightTask = new RightTask(rightConfig, this.timeout);
        RightTask.RightWriteChecker.check(rightTask);
        return rightTask;
    }

    @Getter
    @Setter
    @Slf4j
    public static class RightTask extends SyncWriteBack implements WorkflowTask {

        public static final String KEY = "_rightTask_";

        protected final WorkflowWatcher watcher = WorkflowWatcher.builder().build();

        protected final Long created = System.currentTimeMillis();

        @JsonIgnore
        protected final RightConfig rightConfig;

        protected final String original;

        public RightTask(RightConfig rightConfig, Integer timeout) throws Exception {
            // 没指定就使用Nothing，兼容MCP和A2A
            super(rightConfig.getNotifierWriteBack() != null ? rightConfig.getNotifierWriteBack() : new NothingWriteBack(), rightConfig.getSyncCallable(), null, rightConfig.getInterval(), rightConfig.getTimeout(timeout), System.currentTimeMillis());
            this.original = (this.rightConfig = rightConfig).getQuery();
            this.init();
        }

        protected void init() throws Exception {
            // 填充UserContext默认属性
            this.rightConfig.setUserContext(UserContext.setDefault(this.getUserContext()));
            // 指定Conversation、Chat、Protocol的默认值、
            if (StringUtils.isEmpty(this.getConversation())) {
                this.rightConfig.setConversation(String.valueOf(this.getCreated()));
            }
            if (StringUtils.isEmpty(this.getProtocol())) {
                this.rightConfig.setProtocol(Protocol.CHAT);
            }
            if (StringUtils.isEmpty(this.getChat())) {
                this.rightConfig.setChat(String.valueOf(this.getCreated()));
            }
            this.putMetadata(RightTask.KEY, true);
        }

        @Override
        public List<MediaContext> getMediaContext() {
            return this.rightConfig.getMediaContext();
        }

        @Override
        public Map<String, Object> getMetadata() {
            return this.rightConfig.getMetadata();
        }

        @Override
        public UserContext getUserContext() {
            return this.rightConfig.getUserContext();
        }

        @Override
        public List<History> getHistories() {
            return this.rightConfig.getHistories();
        }

        @Override
        public RightTask incrDeepness() {
            this.rightConfig.incrDeepness();
            return this;
        }

        @Override
        public void setDeepness(Integer deepness) {
            this.rightConfig.setDeepness(deepness);
        }

        @Override
        public Boolean isEntry() {
            return StringUtils.isEmpty(this.getUpstream()) && !this.isFromFunCall() && (this.getDeepness() == null || RedirectContext.DEEPNESS.equals(this.getDeepness()));
        }

        @Override
        public String getConversation() {
            return this.rightConfig.getConversation();
        }

        @Override
        public String getDimension() {
            return StringUtils.joinWith("-", this.getBiz(), this.getChat(), this.getDevice());
        }

        @Override
        public Integer getDeepness() {
            return this.rightConfig.getDeepness();
        }

        @Override
        public String getUpstream() {
            return this.rightConfig.getUpstream();
        }

        @Override
        public Long getConsuming() {
            return this.watcher.getConsuming();
        }

        @Override
        public String getTakeover() {
            return this.rightConfig.getTakeover();
        }

        @Override
        public String getNotifier() {
            return this.rightConfig.getNotifier();
        }

        @Override
        public String getProtocol() {
            return this.rightConfig.getProtocol();
        }

        @Override
        public String getWorkflow() {
            return this.rightConfig.getWorkflow();
        }

        @Override
        public String getOriginal() {
            return this.original;
        }

        @Override
        public String getPrevious() {
            return this.original;
        }

        @Override
        public String getInitial() {
            return this.original;
        }

        @Override
        public String getDevice() {
            return this.getUserContext().getDevice();
        }

        @Override
        public String getQuery() {
            return this.rightConfig.getQuery();
        }

        @Override
        public String getTrace() {
            return this.rightConfig.getTrace();
        }

        @Override
        public String getChat() {
            return this.rightConfig.getChat();
        }

        @Override
        public String getBiz() {
            return this.rightConfig.getBiz();
        }

        @Override
        public void setProviderAndToken(String provider, String token) {
            this.putMetadata(ProviderRequestService.KEY_INTERNAL + ProviderRequestService.KEY_TOKEN, token);
            this.putMetadata(ProviderRequestService.KEY_PROVIDER, provider);
        }

        @Override
        public void setMediaContext(List<MediaContext> mediaContext) {
            this.rightConfig.setMediaContext(mediaContext);
        }

        @Override
        public void addMediaContext(MediaContext mediaContext) {
            List<MediaContext> mediaContexts = this.rightConfig.getMediaContext();
            mediaContexts = mediaContexts != null ? mediaContexts : new ArrayList<MediaContext>();
            mediaContexts.add(mediaContext);
            this.rightConfig.setMediaContext(mediaContexts);
        }

        @Override
        public void setUserContext(UserContext userContext) {
            this.rightConfig.setUserContext(userContext);
        }

        @Override
        public void setHistories(List<History> histories) {
            this.rightConfig.setHistories(histories);
        }

        @Override
        public void addHistories(List<History> histories) {
            this.rightConfig.setHistories(histories);
        }

        @Override
        public void setWorkflow(String workflow) {
            this.rightConfig.setWorkflow(workflow);
        }

        @Override
        public void setNotifier(String notifier) {
            this.rightConfig.setNotifier(notifier);
        }

        @Override
        public void setProtocol(String protocol) {
            this.rightConfig.setProtocol(protocol);
        }

        @Override
        public void setUpstream(String upstream) {
            this.rightConfig.setUpstream(upstream);
        }

        @Override
        public void setTakeover(String takeover) {
            this.rightConfig.setTakeover(takeover);
        }

        public void setTrace(String trace) {
            this.rightConfig.setTrace(trace);
        }

        @Override
        public void setQuery(String query) {
            this.rightConfig.setQuery(query);
        }

        @Override
        public void setChat(String chat) {
            this.rightConfig.setChat(chat);
        }

        @Override
        public void setBiz(String biz) {
            this.rightConfig.setBiz(biz);
        }

        @Override
        public <T> T getMetadata(String key, Class<T> clazz) throws Exception {
            return !CollectionUtils.isEmpty(this.rightConfig.getMetadata()) ? clazz.cast(this.rightConfig.getMetadata().get(key)) : null;
        }

        @Override
        public <T> T delMetadata(String key, Class<T> clazz) throws Exception {
            T t = this.getMetadata(key, clazz);
            this.delMetadata(key);
            return t;
        }

        @Override
        public void putMetadata(String key, Object val) {
            this.getMetadata().put(key, val);
        }

        @Override
        public void delMetadata(String key) {
            if (!CollectionUtils.isEmpty(this.rightConfig.getMetadata())) {
                this.rightConfig.getMetadata().remove(key);
            }
        }

        @Override
        public Boolean containMetadata(String key) {
            return MapUtils.getObject(this.getMetadata(), key) != null;
        }

        @Override
        public void beginFunCallTrack(String funCallTrack) {
            this.rightConfig.setFunCallTrack(funCallTrack);
        }

        @Override
        public void beginFunCallTrack() {
            // 默认FunCall的ID为UUID
            this.beginFunCallTrack(UUID.randomUUID().toString());
        }

        @Override
        public void beginChatTrack() {
            this.rightConfig.setChatTrack(true);
        }

        @Override
        public void closeFunCallTrack() {
            this.rightConfig.setFunCallTrack(null);
        }

        @Override
        public String getFunCallTrack() {
            return this.rightConfig.getFunCallTrack();
        }

        @Override
        public Boolean containFunCallTrack() {
            return !StringUtils.isEmpty(this.rightConfig.getFunCallTrack());
        }

        @Override
        public Boolean containHistories() {
            return !CollectionUtils.isEmpty(this.getHistories());
        }

        @Override
        public RightTask printQuery() {
            if (log.isInfoEnabled()) {
                log.info("The query={}", this.getQuery());
            }
            return this;
        }

        @Override
        public RightTask emptyQuery() {
            this.rightConfig.setQuery(null);
            return this;
        }

        @Override
        public Boolean containChatTrack() {
            return this.rightConfig.getChatTrack();
        }

        @Override
        public Boolean isFromFunMerge() {
            return ProviderRequestService.isFromFunMerge(this.getMetadata());
        }

        @Override
        public Boolean isFromInternal() {
            return MapUtils.getBoolean(this.getMetadata(), RightServiceImpl.RightTask.KEY, false);
        }

        @Override
        public Boolean isFromFunCall() {
            return ProviderRequestService.isFromFunCall(this.getMetadata());
        }

        @Override
        public void setObjectQuery(Object object) throws Exception {
            this.rightConfig.setObjectQuery(object);
        }

        @Override
        public <T> T getObjectQuery(Class<T> clazz) throws Exception {
            return this.rightConfig.getObjectQuery(clazz);
        }

        @Override
        public void resetQuery() {
            this.rightConfig.setQuery(this.rightConfig.getMarkQuery());
        }

        @Override
        public void markQuery() {
            this.rightConfig.setMarkQuery(this.rightConfig.getQuery());
        }

        @Override
        public void writeSource(Segment segment) throws Exception {
            if (TakeoverException.isTakeover(segment.getCode())) {
                // Takeover阻断
                if (log.isDebugEnabled()) {
                    log.debug("The takeover response will be ignored");
                }
                return;
            }
            if (this.rightConfig.getNotifierWriteBack() != null) {
                // A2A转发
                super.writeSource(segment);
            } else {
                // MCP回源
                this.writeBack(segment);
            }
        }

        public static class RightWriteChecker {

            public static void check(RightTask rightWrite) {
                Assert.hasText(rightWrite.getConversation(), "Conversation can not be empty");
                Assert.notNull(rightWrite.getUserContext(), "User Context can not be empty");
                Assert.notNull(rightWrite.getCreated(), "Timestamp can not be empty");
                Assert.notNull(rightWrite.getProtocol(), "Protocol can not be empty");
                Assert.hasText(rightWrite.getWorkflow(), "Workflow can not be empty");
                Assert.hasText(rightWrite.getTrace(), "Trace can not be empty");
                Assert.hasText(rightWrite.getChat(), "Chat can not be empty");
                Assert.hasText(rightWrite.getBiz(), "Biz can not be empty");
                UserContext.UserContextChecker.check(rightWrite.getUserContext());
            }
        }
    }

    @ConditionalOnProperty(name = "integration.enable", havingValue = "true", matchIfMissing = false)
    @Configuration
    @Setter
    @Getter
    public static class InitConfig {

        @Autowired
        protected TraceService traceService;

        @Autowired
        protected Workflow workflow;

        @Value("${integration.timeout:1800000}")
        protected Integer timeout;

        @Bean
        @ConditionalOnMissingBean(value = RightService.class)
        public RightService rightService() throws Exception {
            RightServiceImpl rightService = new RightServiceImpl();
            BeanUtils.copyProperties(this, rightService);
            log.info("RightServiceImpl inited: timeout={}", rightService.getTimeout());
            return rightService;
        }
    }
}