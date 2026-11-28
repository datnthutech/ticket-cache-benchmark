package com.xxxx.ddd.domain.model.entity;

import com.xxxx.ddd.domain.model.enums.TicketStatus;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.time.LocalDateTime;

/**
 * Domain entity: Ticket (sự kiện / đợt mở bán vé) - bảng `ticket`.
 * Thuần domain, KHÔNG phụ thuộc JPA (mapping DB nằm ở infrastructure).
 */
@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class Ticket {
    private Long id;
    private String name;
    private String desc;
    private LocalDateTime startTime;
    private LocalDateTime endTime;
    private TicketStatus status;
    private LocalDateTime updatedAt;
    private LocalDateTime createdAt;

    /** Đang trong khung giờ mở bán và status = ACTIVE */
    public boolean isOnSale(LocalDateTime now) {
        return status == TicketStatus.ACTIVE
                && startTime != null && endTime != null
                && !now.isBefore(startTime) && now.isBefore(endTime);
    }
}
