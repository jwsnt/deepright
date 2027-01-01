package ai.open.right;

import ai.open.right.protocol.ProtocolCode;

public class TakeoverException extends WorkflowException {

    public TakeoverException(String message) {
        super(message, ProtocolCode.I001);
        super.needSilent();
    }

    protected TakeoverException() {
        super("", ProtocolCode.I001);
        super.needSilent();
    }

    @Override
    public TakeoverException needSilent() {
        super.needSilent();
        return this;
    }

    public static Boolean shouldProcess(Throwable throwable) {
        return ProtocolCode.I001.equals(WorkflowException.code(throwable));
    }

    // 已处理过，空报文
    public static Boolean shouldEmpty(Throwable throwable) {
        return TakeoverException.isTakeover(throwable) && !TakeoverException.shouldProcess(throwable);
    }

    public static Boolean isTakeover(Throwable throwable) {
        return TakeoverException.class.isAssignableFrom(throwable.getClass()) || TakeoverException.isTakeover(WorkflowException.code(throwable));
    }

    public static Boolean isTakeover(Integer throwable) {
        return ProtocolCode.I001.equals(throwable) || ProtocolCode.I002.equals(throwable);
    }

    // 标记已经处理过的异常
    public static Throwable process(Throwable throwable) {
        if (WorkflowException.class.isAssignableFrom(throwable.getClass())) {
            WorkflowException.class.cast(throwable).code = ProtocolCode.I002;
        }
        return throwable;
    }

    public static TakeoverException create() {
        return new TakeoverException();
    }
}
