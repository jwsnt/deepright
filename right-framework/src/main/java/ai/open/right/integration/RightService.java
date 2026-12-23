package ai.open.right.integration;

import ai.open.right.workflow.sync.SyncWriteBack;

public interface RightService {

    public SyncWriteBack get(RightConfig rightConfig) throws Exception;
}
