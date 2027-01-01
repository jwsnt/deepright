package ai.open.right.workflow.notify;

import ai.open.right.WorkflowException;
import ai.open.right.protocol.ProtocolCode;
import ai.open.right.workflow.flow.llm.Segment;
import lombok.Getter;
import lombok.Setter;

public interface NotifierWriteBack extends NotifierTrack {

    public String getWorkflow();

    // TakeOver的Notifier模式
    public String getTakeover();

    public String getBiz();

    public void setTakeover(String takeover);

    // 写入顶层通道（通常为调用端）
    public void writeSource(Segment segment) throws Exception;

    // 写入上层通道（发起Chain的）
    public void writeBack(Segment segment) throws Exception;

    // 执行时忽略通道是否关闭
    public void ignoreClosed() throws Exception;

    // 是否已关闭
    public void checkClosed() throws Exception;

    public Boolean isClosed() throws Exception;

    public void close() throws Exception;

    @Getter
    @Setter
    public class NothingWriteBack implements NotifierWriteBack {

        protected Boolean ignoreClosed = false;

        protected Boolean closed = false;

        protected String takeover;

        protected String workflow;

        protected String biz;

        @Override
        public void beginFunCallTrack(String funCallTrack) {
        }

        @Override
        public void beginFunCallTrack() {
        }

        @Override
        public void beginChatTrack() {
        }

        @Override
        public void closeFunCallTrack() {
        }

        @Override
        public String getFunCallTrack() {
            return null;
        }

        @Override
        public Boolean containFunCallTrack() {
            return false;
        }

        @Override
        public Boolean containChatTrack() {
            return false;
        }

        @Override
        public void writeSource(Segment segment) throws Exception {
        }

        @Override
        public void writeBack(Segment segment) throws Exception {
        }

        @Override
        public void ignoreClosed() throws Exception {
            this.ignoreClosed = true;
        }

        @Override
        public void checkClosed() throws Exception {
            if (!this.getIgnoreClosed() && this.getClosed()) {
                // 静默异常，标记被动关闭
                throw new WorkflowException("The task (notifier) was closed", ProtocolCode.C915).needSilent();
            }
        }

        @Override
        public Boolean isClosed() throws Exception {
            return this.closed;
        }

        @Override
        public void close() throws Exception {
            this.closed = true;
        }
    }
}
