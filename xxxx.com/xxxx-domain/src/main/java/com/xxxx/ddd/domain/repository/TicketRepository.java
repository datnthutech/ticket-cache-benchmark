package com.xxxx.ddd.domain.repository;

import com.xxxx.ddd.domain.model.entity.Ticket;
import com.xxxx.ddd.domain.model.enums.TicketStatus;

import java.util.List;
import java.util.Optional;

/**
 * Port (domain) - implement tại infrastructure.
 */
public interface TicketRepository {
    Optional<Ticket> findById(Long id);

    /**
     * @param status null = lấy tất cả
     * @param page   bắt đầu từ 0
     */
    List<Ticket> findAll(TicketStatus status, int page, int size);
}
