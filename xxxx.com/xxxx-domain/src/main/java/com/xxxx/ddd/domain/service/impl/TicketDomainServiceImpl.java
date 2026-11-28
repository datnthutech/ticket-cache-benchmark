package com.xxxx.ddd.domain.service.impl;

import com.xxxx.ddd.domain.exception.TicketNotFoundException;
import com.xxxx.ddd.domain.model.entity.Ticket;
import com.xxxx.ddd.domain.model.enums.TicketStatus;
import com.xxxx.ddd.domain.repository.TicketRepository;
import com.xxxx.ddd.domain.service.TicketDomainService;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;

import java.util.List;

@Service
@RequiredArgsConstructor
public class TicketDomainServiceImpl implements TicketDomainService {

    private final TicketRepository ticketRepository;

    @Override
    public Ticket getTicketById(Long ticketId) {
        return ticketRepository.findById(ticketId)
                .orElseThrow(() -> new TicketNotFoundException("Ticket not found: id=" + ticketId));
    }

    @Override
    public List<Ticket> getTickets(TicketStatus status, int page, int size) {
        return ticketRepository.findAll(status, page, size);
    }
}
