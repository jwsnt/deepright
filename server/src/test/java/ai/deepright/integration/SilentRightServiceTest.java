package ai.deepright.integration;

import ai.open.right.integration.RightConfig;
import ai.open.right.integration.impl.RightServiceImpl;
import ai.open.right.workflow.flow.llm.provider.ProviderRequestService;
import org.junit.jupiter.api.Test;

import java.util.HashMap;

import static org.junit.jupiter.api.Assertions.assertSame;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.junit.jupiter.api.Assertions.assertFalse;

class SilentRightServiceTest {

    private static class ExposedSilentRightService extends SilentRightService {
        RightTask addSilentMetadata(RightTask task) throws Exception {
            return this.buildMetadata(task);
        }
    }

    @Test
    void silentMetadataIsAddedToInternalRightTask() throws Exception {
        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(
                RightConfig.builder().query("query").biz("biz").trace("trace").workflow("workflow")
                        .metadata(new HashMap<>()).build(),
                1000);
        ExposedSilentRightService service = new ExposedSilentRightService();

        assertSame(task, service.addSilentMetadata(task));
        assertTrue(task.getMetadata().containsKey(ProviderRequestService.KEY_INTERNAL + "printReason"));
        assertFalse((Boolean) task.getMetadata().get(ProviderRequestService.KEY_INTERNAL + "printReason"));
        assertTrue((Boolean) task.getMetadata().get("silent"));
    }
}
