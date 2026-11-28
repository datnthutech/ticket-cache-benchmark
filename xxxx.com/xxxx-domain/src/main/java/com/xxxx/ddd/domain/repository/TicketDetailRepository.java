package com.xxxx.ddd.domain.repository;

import com.xxxx.ddd.domain.model.entity.TicketDetail;

import java.util.List;
import java.util.Optional;

/**
 * Port (domain) - implement tại infrastructure.
 */
public interface TicketDetailRepository {
    Optional<TicketDetail> findById(Long id);

    List<TicketDetail> findByTicketId(Long ticketId);
}
