package com.xxxx.ddd.application.model.mapper;

import com.xxxx.ddd.application.model.TicketDTO;
import com.xxxx.ddd.application.model.TicketDetailDTO;
import com.xxxx.ddd.domain.model.entity.Ticket;
import com.xxxx.ddd.domain.model.entity.TicketDetail;

import java.time.LocalDateTime;
import java.util.List;

/**
 * Domain entity -> DTO trả ra ngoài.
 */
public final class TicketMapper {

    private TicketMapper() {
    }

    public static TicketDTO toDTO(Ticket ticket, List<TicketDetail> details) {
        LocalDateTime now = LocalDateTime.now();
        return TicketDTO.builder()
                .id(ticket.getId())
                .name(ticket.getName())
                .desc(ticket.getDesc())
                .startTime(ticket.getStartTime())
                .endTime(ticket.getEndTime())
                .status(ticket.getStatus().name())
                .onSale(ticket.isOnSale(now))
                .items(details == null ? null : details.stream().map(TicketMapper::toDTO).toList())
                .build();
    }

    public static TicketDetailDTO toDTO(TicketDetail d) {
        return TicketDetailDTO.builder()
                .id(d.getId())
                .ticketId(d.getActivityId())
                .name(d.getName())
                .description(d.getDescription())
                .stockInitial(d.getStockInitial())
                .stockAvailable(d.getStockAvailable())
                .isStockPrepared(d.getIsStockPrepared())
                .priceOriginal(d.getPriceOriginal())
                .priceFlash(d.getPriceFlash())
                .saleStartTime(d.getSaleStartTime())
                .saleEndTime(d.getSaleEndTime())
                .status(d.getStatus().name())
                .soldOut(d.isSoldOut())
                .onSale(d.isOnSale(LocalDateTime.now()))
                .build();
    }
}
