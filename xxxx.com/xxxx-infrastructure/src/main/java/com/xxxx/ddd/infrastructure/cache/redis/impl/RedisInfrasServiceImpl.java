package com.xxxx.ddd.infrastructure.cache.redis.impl;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.xxxx.ddd.infrastructure.cache.redis.RedisInfrasService;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import java.time.Duration;

@Slf4j
@Service
@RequiredArgsConstructor
public class RedisInfrasServiceImpl implements RedisInfrasService {

    private final StringRedisTemplate stringRedisTemplate;
    private final ObjectMapper objectMapper; // ObjectMapper của Spring: đã có JavaTimeModule cho LocalDateTime

    @Override
    public void setString(String key, String value, Duration ttl) {
        stringRedisTemplate.opsForValue().set(key, value, ttl);
    }

    @Override
    public String getString(String key) {
        return stringRedisTemplate.opsForValue().get(key);
    }

    @Override
    public <T> void setObject(String key, T value, Duration ttl) {
        try {
            stringRedisTemplate.opsForValue().set(key, objectMapper.writeValueAsString(value), ttl);
        } catch (JsonProcessingException e) {
            log.error("Redis setObject serialize error: key={}", key, e);
        }
    }

    @Override
    public <T> T getObject(String key, Class<T> targetClass) {
        String json = stringRedisTemplate.opsForValue().get(key);
        if (json == null) {
            return null;
        }
        try {
            return objectMapper.readValue(json, targetClass);
        } catch (JsonProcessingException e) {
            log.error("Redis getObject deserialize error: key={}", key, e);
            return null;
        }
    }

    @Override
    public void delete(String key) {
        stringRedisTemplate.delete(key);
    }
}
