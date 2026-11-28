package com.xxxx.ddd.infrastructure.persistence.mapper;

import com.xxxx.ddd.infrastructure.persistence.entity.TicketEntity;
import org.springframework.data.domain.Page;
import org.springframework.data.domain.Pageable;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

@Repository
public interface TicketJPAMapper extends JpaRepository<TicketEntity, Long> {
    Page<TicketEntity> findByStatus(Integer status, Pageable pageable);
}
