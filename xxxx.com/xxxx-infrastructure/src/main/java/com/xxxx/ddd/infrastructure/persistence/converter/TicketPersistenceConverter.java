package com.xxxx.ddd.infrastructure.persistence.converter;

import com.xxxx.ddd.domain.model.entity.Ticket;
import com.xxxx.ddd.domain.model.entity.TicketDetail;
import com.xxxx.ddd.domain.model.enums.TicketStatus;
import com.xxxx.ddd.infrastructure.persistence.entity.TicketDetailEntity;
import com.xxxx.ddd.infrastructure.persistence.entity.TicketEntity;

/**
 * Chuyển đổi JPA entity (infrastructure) <-> domain entity.
 */
public final class TicketPersistenceConverter {

    private TicketPersistenceConverter() {
    }

    public static Ticket toDomain(TicketEntity e) {
        if (e == null) {
            return null;
        }
        return Ticket.builder()
                .id(e.getId())
                .name(e.getName())
                .desc(e.getDesc())
                .startTime(e.getStartTime())
                .endTime(e.getEndTime())
                .status(TicketStatus.fromCode(e.getStatus()))
                .updatedAt(e.getUpdatedAt())
                .createdAt(e.getCreatedAt())
                .build();
    }

    public static TicketDetail toDomain(TicketDetailEntity e) {
        if (e == null) {
            return null;
        }
        return TicketDetail.builder()
                .id(e.getId())
                .name(e.getName())
                .description(e.getDescription())
                .stockInitial(e.getStockInitial())
                .stockAvailable(e.getStockAvailable())
                .isStockPrepared(e.getIsStockPrepared())
                .priceOriginal(e.getPriceOriginal())
                .priceFlash(e.getPriceFlash())
                .saleStartTime(e.getSaleStartTime())
                .saleEndTime(e.getSaleEndTime())
                .status(TicketStatus.fromCode(e.getStatus()))
                .activityId(e.getActivityId())
                .updatedAt(e.getUpdatedAt())
                .createdAt(e.getCreatedAt())
                .build();
    }
}
