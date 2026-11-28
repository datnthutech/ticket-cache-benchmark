package com.xxxx.ddd.application.model.cache;

import com.xxxx.ddd.domain.model.entity.TicketDetail;

/**
 * Giá trị lưu trong cache (local + Redis).
 * Bọc lại để phân biệt 2 trường hợp:
 *   - cache MISS      : get() trả về null (chưa có wrapper)
 *   - cache HIT null  : wrapper != null nhưng data == null (DB không có bản ghi -> đã cache null)
 */
public record TicketDetailCache(TicketDetail data, long cachedAt) {

    public static TicketDetailCache of(TicketDetail data) {
        return new TicketDetailCache(data, System.currentTimeMillis());
    }
}
