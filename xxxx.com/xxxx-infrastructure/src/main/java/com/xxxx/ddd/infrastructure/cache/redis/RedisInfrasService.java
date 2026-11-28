package com.xxxx.ddd.infrastructure.cache.redis;

import java.time.Duration;

/**
 * Thao tác Redis (distributed cache) - value lưu dạng JSON.
 */
public interface RedisInfrasService {

    void setString(String key, String value, Duration ttl);

    String getString(String key);

    <T> void setObject(String key, T value, Duration ttl);

    /** @return null nếu key không tồn tại hoặc không đọc được */
    <T> T getObject(String key, Class<T> targetClass);

    void delete(String key);
}
