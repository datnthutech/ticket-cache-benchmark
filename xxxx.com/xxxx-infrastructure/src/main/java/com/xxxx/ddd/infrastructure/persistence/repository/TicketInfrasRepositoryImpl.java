package com.xxxx.ddd.infrastructure.persistence.repository;

import com.xxxx.ddd.domain.model.entity.Ticket;
import com.xxxx.ddd.domain.model.enums.TicketStatus;
import com.xxxx.ddd.domain.repository.TicketRepository;
import com.xxxx.ddd.infrastructure.persistence.converter.TicketPersistenceConverter;
import com.xxxx.ddd.infrastructure.persistence.entity.TicketEntity;
import com.xxxx.ddd.infrastructure.persistence.mapper.TicketJPAMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.data.domain.Page;
import org.springframework.data.domain.PageRequest;
import org.springframework.data.domain.Sort;
import org.springframework.stereotype.Service;

import java.util.List;
import java.util.Optional;

@Service
@RequiredArgsConstructor
public class TicketInfrasRepositoryImpl implements TicketRepository {

    private final TicketJPAMapper ticketJPAMapper;

    @Override
    public Optional<Ticket> findById(Long id) {
        return ticketJPAMapper.findById(id).map(TicketPersistenceConverter::toDomain);
    }

    @Override
    public List<Ticket> findAll(TicketStatus status, int page, int size) {
        PageRequest pageable = PageRequest.of(page, size, Sort.by(Sort.Direction.ASC, "id"));
        Page<TicketEntity> result = (status == null)
                ? ticketJPAMapper.findAll(pageable)
                : ticketJPAMapper.findByStatus(status.getCode(), pageable);
        return result.map(TicketPersistenceConverter::toDomain).getContent();
    }
}
