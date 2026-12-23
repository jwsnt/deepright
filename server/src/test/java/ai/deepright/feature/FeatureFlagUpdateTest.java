package ai.deepright.feature;

import ai.open.right.workflow.flow.WorkflowTask;
import org.junit.jupiter.api.Test;

import java.util.HashMap;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class FeatureFlagUpdateTest {

    @Test
    void soulAndUserUpdateFlagsReadTheirNamedMetadataKeys() throws Exception {
        WorkflowTask task = mock(WorkflowTask.class);
        Map<String, Object> metadata = new HashMap<>();
        when(task.getMetadata()).thenReturn(metadata);

        assertFalse(FeatureFlag.isDisabledSoul(task));
        assertFalse(FeatureFlag.isDisableUser(task));
        metadata.put(FeatureFlag.KEY_SOUL_UPDATE, true);
        assertTrue(FeatureFlag.isDisabledSoul(task));
        assertFalse(FeatureFlag.isDisableUser(task));
        metadata.put(FeatureFlag.KEY_USER_UPDATE, true);
        assertTrue(FeatureFlag.isDisableUser(task));
        assertTrue(FeatureFlag.isDisabledProfile(task));
        metadata.put(FeatureFlag.KEY_SOUL_UPDATE, false);
        assertFalse(FeatureFlag.isDisabledProfile(task));
    }
}
