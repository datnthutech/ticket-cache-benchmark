package com.xxxx.ddd.infrastructure.persistence.repository;

import com.xxxx.ddd.domain.model.entity.TicketDetail;
import com.xxxx.ddd.domain.repository.TicketDetailRepository;
import com.xxxx.ddd.infrastructure.persistence.converter.TicketPersistenceConverter;
import com.xxxx.ddd.infrastructure.persistence.mapper.TicketDetailJPAMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;

import java.util.List;
import java.util.Optional;

@Service
@RequiredArgsConstructor
public class TicketDetailInfrasRepositoryImpl implements TicketDetailRepository {

    private final TicketDetailJPAMapper ticketDetailJPAMapper;

    @Override
    public Optional<TicketDetail> findById(Long id) {
        return ticketDetailJPAMapper.findById(id).map(TicketPersistenceConverter::toDomain);
    }

    @Override
    public List<TicketDetail> findByTicketId(Long ticketId) {
        return ticketDetailJPAMapper.findByActivityIdOrderByIdAsc(ticketId).stream()
                .map(TicketPersistenceConverter::toDomain)
                .toList();
    }
}
