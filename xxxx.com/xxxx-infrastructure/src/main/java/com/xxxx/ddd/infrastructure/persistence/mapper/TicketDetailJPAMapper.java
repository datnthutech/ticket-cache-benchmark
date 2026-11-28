package com.xxxx.ddd.infrastructure.persistence.mapper;

import com.xxxx.ddd.infrastructure.persistence.entity.TicketDetailEntity;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;

@Repository
public interface TicketDetailJPAMapper extends JpaRepository<TicketDetailEntity, Long> {
    List<TicketDetailEntity> findByActivityIdOrderByIdAsc(Long activityId);
}
