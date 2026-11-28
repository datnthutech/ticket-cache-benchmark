package com.xxxx.ddd.domain.service;

import com.xxxx.ddd.domain.model.entity.Ticket;
import com.xxxx.ddd.domain.model.enums.TicketStatus;

import java.util.List;

public interface TicketDomainService {
    Ticket getTicketById(Long ticketId);

    List<Ticket> getTickets(TicketStatus status, int page, int size);
}
