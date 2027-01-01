package ai.open.right;

import org.junit.Assert;
import org.junit.Test;
import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.read.ListAppender;
import org.slf4j.LoggerFactory;

public class TakeoverExceptionTest {

    @Test
    public void testCodeAndInheritance() {
        TakeoverException takeoverException = TakeoverException.create();
        Assert.assertEquals(Integer.valueOf(-101), takeoverException.getCode());
        Assert.assertTrue(takeoverException instanceof WorkflowException);
        Assert.assertTrue(takeoverException.getSilent());
    }

    @Test
    public void needSlient_returnsThis() {
        TakeoverException e = TakeoverException.create();
        TakeoverException result = e.needSilent();
        Assert.assertSame("needSlient() 应返回 this", e, result);
    }

    @Test
    public void takeoverStatusAndProcessingUseProtocolCode() {
        TakeoverException typedTakeover = TakeoverException.create();
        Assert.assertTrue(TakeoverException.isTakeover(typedTakeover));
        Assert.assertTrue(TakeoverException.shouldProcess(typedTakeover));
        Assert.assertFalse(TakeoverException.shouldEmpty(typedTakeover));

        WorkflowException initial = new WorkflowException("recommended memory", -101);
        Assert.assertTrue(TakeoverException.isTakeover(initial));
        Assert.assertTrue(TakeoverException.isTakeover(Integer.valueOf(-101)));
        Assert.assertTrue(TakeoverException.isTakeover(Integer.valueOf(-102)));
        Assert.assertFalse(TakeoverException.isTakeover(Integer.valueOf(500)));
        Assert.assertTrue(TakeoverException.shouldProcess(initial));
        Assert.assertFalse(TakeoverException.shouldEmpty(initial));

        TakeoverException.process(initial);
        Assert.assertEquals(Integer.valueOf(-102), initial.getCode());
        Assert.assertTrue(TakeoverException.isTakeover(initial));
        Assert.assertFalse(TakeoverException.shouldProcess(initial));
        Assert.assertTrue(TakeoverException.shouldEmpty(initial));
    }

    @Test
    public void constructorPreservesRecommendedMemory() {
        TakeoverException takeoverException = new TakeoverException("remember this");
        Assert.assertEquals("remember this", takeoverException.getMessage());
        Assert.assertEquals(Integer.valueOf(-101), takeoverException.getCode());
        Assert.assertTrue(takeoverException.getSilent());
    }

    @Test
    public void nonWorkflowThrowableIsNotMutatedOrMarkedForProcessing() {
        RuntimeException exception = new RuntimeException("ordinary error");
        Assert.assertSame(exception, TakeoverException.process(exception));
        Assert.assertFalse(TakeoverException.isTakeover(exception));
        Assert.assertFalse(TakeoverException.shouldProcess(exception));
        Assert.assertFalse(TakeoverException.shouldEmpty(exception));
    }

    @Test
    public void takeoverErrorsAreNotLoggedByWorkflowException() {
        Logger logger = (Logger) LoggerFactory.getLogger(WorkflowException.class);
        ListAppender<ILoggingEvent> appender = new ListAppender<>();
        appender.start();
        Level oldLevel = logger.getLevel();
        logger.setLevel(Level.INFO);
        logger.addAppender(appender);
        try {
            WorkflowException.dolog(new WorkflowException("memory", -101));
            Assert.assertTrue(appender.list.isEmpty());
        } finally {
            logger.setLevel(oldLevel);
            logger.detachAndStopAllAppenders();
        }
    }
}
