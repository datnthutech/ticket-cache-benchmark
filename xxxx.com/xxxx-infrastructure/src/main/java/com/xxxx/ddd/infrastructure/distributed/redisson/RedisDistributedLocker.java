package com.xxxx.ddd.infrastructure.distributed.redisson;

import java.util.concurrent.TimeUnit;

public interface RedisDistributedLocker {

    /**
     * @param waitTime  thời gian tối đa chờ để lấy được lock
     * @param leaseTime lock tự hết hạn sau khoảng này (tránh deadlock nếu instance chết)
     */
    boolean tryLock(long waitTime, long leaseTime, TimeUnit unit) throws InterruptedException;

    void unlock();

    boolean isLocked();

    boolean isHeldByCurrentThread();
}
