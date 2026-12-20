package ai.open.right.workflow.flow.llm.provider.minimax;

import ai.open.right.ObjectBuilder;
import ai.open.right.workflow.config.impl.NamesServiceImpl;
import ai.open.right.workflow.flow.llm.Message;
import ai.open.right.workflow.flow.llm.provider.anthropic.AnthropicRequest;
import ai.open.right.workflow.flow.llm.provider.anthropic.AnthropicStream;
import ai.open.right.workflow.flow.llm.provider.minimax.MiniMaxStream;
import ai.open.right.workflow.flow.llm.signal.SignalStream;
import ai.open.right.workflow.flow.llm.store.history.impl.RedisHistoryStore;
import ai.open.right.workflow.flow.media.impl.MediaInlineServiceImpl;
import ai.open.right.workflow.notify.impl.NotifierServiceImpl;
import org.easymock.EasyMock;
import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.Test;

/**
 * MiniMaxQueryService 及其内部类 InitConfig 的单元测试
 */
public class MiniMaxQueryServiceTest {

    @Test
    public void testRequestAndRouter() {
        MiniMaxQueryService service = new MiniMaxQueryService();
        MiniMaxRequestService requestService = EasyMock.createMock(MiniMaxRequestService.class);
        MiniMaxRouter router = EasyMock.createMock(MiniMaxRouter.class);

        // 设置 Mock 对象
        service.setMiniMaxRequestService(requestService);
        service.setMiniMaxRouter(router);

        // 验证内部获取 request 和 router 的逻辑
        Assertions.assertEquals(requestService, service.request());
        Assertions.assertEquals(router, service.router());
        Assertions.assertEquals(requestService, service.getMiniMaxRequestService());
        Assertions.assertEquals(router, service.getMiniMaxRouter());
    }

    @Test
    public void testInitConfig() throws Exception {
        MiniMaxQueryService.InitConfig initConfig = new MiniMaxQueryService.InitConfig();
        // 修复 typo: MiniMockRequestService -> MiniMaxRequestService
        MiniMaxRequestService requestService = EasyMock.createMock(MiniMaxRequestService.class);
        MiniMaxRouter router = EasyMock.createMock(MiniMaxRouter.class);

        // 设置 InitConfig 的属性
        initConfig.setMiniMaxRequestService(requestService);
        initConfig.setMiniMaxRouter(router);

        // 验证 InitConfig 的属性设置与获取
        Assertions.assertEquals(requestService, initConfig.getMiniMaxRequestService());
        Assertions.assertEquals(router, initConfig.getMiniMaxRouter());

        // 测试 Bean 初始化方法，验证属性是否通过 BeanUtils 拷贝到 service 中
        MiniMaxQueryService result = initConfig.miniMaxQueryService();
        Assertions.assertNotNull(result);
        Assertions.assertEquals(requestService, result.getMiniMaxRequestService());
        Assertions.assertEquals(router, result.getMiniMaxRouter());
    }

    @Test
    public void testStreamCreatesMiniMaxStream() throws Exception {
        MiniMaxQueryService service = new MiniMaxQueryService();
        service.setNotifierService(ObjectBuilder.buildNotifierManagerWithimplement());
        service.setHistoryStore(new RedisHistoryStore());
        service.setNamesService(new NamesServiceImpl());
        service.setMediaInlineService(new MediaInlineServiceImpl());

        AnthropicRequest request = new AnthropicRequest();
        request.setMessage(Message.build(ObjectBuilder.buildLLMQuery()));
        AnthropicStream stream = service.stream(EasyMock.createMock(SignalStream.class), request);

        Assertions.assertEquals(MiniMaxStream.class, stream.getClass());
        Assertions.assertSame(request, stream.getRequest());
    }
}

