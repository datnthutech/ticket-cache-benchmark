package com.xxxx.ddd.domain.model.entity;

import com.xxxx.ddd.domain.model.enums.TicketStatus;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.time.LocalDateTime;

/**
 * Domain entity: TicketDetail (loại vé chi tiết) - bảng `ticket_item`.
 * activityId = ticket.id
 */
@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class TicketDetail {
    private Long id;
    private String name;
    private String description;
    private Integer stockInitial;
    private Integer stockAvailable;
    private Boolean isStockPrepared;
    private Long priceOriginal;
    private Long priceFlash;
    private LocalDateTime saleStartTime;
    private LocalDateTime saleEndTime;
    private TicketStatus status;
    private Long activityId;
    private LocalDateTime updatedAt;
    private LocalDateTime createdAt;

    public boolean isSoldOut() {
        return stockAvailable == null || stockAvailable <= 0;
    }

    /** Đang trong khung flash sale, status = ACTIVE và còn vé */
    public boolean isOnSale(LocalDateTime now) {
        return status == TicketStatus.ACTIVE
                && !isSoldOut()
                && saleStartTime != null && saleEndTime != null
                && !now.isBefore(saleStartTime) && now.isBefore(saleEndTime);
    }
}
