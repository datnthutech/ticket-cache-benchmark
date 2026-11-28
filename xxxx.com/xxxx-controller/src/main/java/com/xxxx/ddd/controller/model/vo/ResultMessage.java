package com.xxxx.ddd.controller.model.vo;

import java.time.LocalDateTime;

/**
 * Response wrapper chung cho API.
 */
public record ResultMessage<T>(int code, String message, T data, LocalDateTime timestamp) {

    public static <T> ResultMessage<T> success(T data) {
        return new ResultMessage<>(200, "success", data, LocalDateTime.now());
    }

    public static <T> ResultMessage<T> error(int code, String message) {
        return new ResultMessage<>(code, message, null, LocalDateTime.now());
    }
}
