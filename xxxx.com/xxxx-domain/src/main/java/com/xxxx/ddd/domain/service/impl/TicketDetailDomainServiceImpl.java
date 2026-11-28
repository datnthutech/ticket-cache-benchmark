package com.xxxx.ddd.domain.service.impl;

import com.xxxx.ddd.domain.exception.TicketNotFoundException;
import com.xxxx.ddd.domain.model.entity.TicketDetail;
import com.xxxx.ddd.domain.repository.TicketDetailRepository;
import com.xxxx.ddd.domain.service.TicketDetailDomainService;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;

import java.util.List;

@Service
@RequiredArgsConstructor
public class TicketDetailDomainServiceImpl implements TicketDetailDomainService {

    private final TicketDetailRepository ticketDetailRepository;

    @Override
    public TicketDetail getTicketDetailById(Long ticketId, Long detailId) {
        return ticketDetailRepository.findById(detailId)
                .filter(detail -> detail.getActivityId().equals(ticketId))
                .orElseThrow(() -> new TicketNotFoundException(
                        "Ticket detail not found: ticketId=" + ticketId + ", detailId=" + detailId));
    }

    /**
     * V2: KHÔNG throw khi không tìm thấy mà trả về null,
     * để tầng application cache được cả kết quả null (chống cache penetration).
     */
    @Override
    public TicketDetail getTicketDetailByIdV2(Long ticketId, Long detailId) {
        return ticketDetailRepository.findById(detailId)
                .filter(detail -> detail.getActivityId().equals(ticketId))
                .orElse(null);
    }

    @Override
    public List<TicketDetail> getTicketDetailsByTicketId(Long ticketId) {
        return ticketDetailRepository.findByTicketId(ticketId);
    }
}
