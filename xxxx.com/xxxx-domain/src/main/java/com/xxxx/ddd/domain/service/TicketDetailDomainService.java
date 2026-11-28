package com.xxxx.ddd.domain.service;

import com.xxxx.ddd.domain.model.entity.TicketDetail;

import java.util.List;

public interface TicketDetailDomainService {
    /**
     * Lấy chi tiết 1 loại vé, đảm bảo nó thuộc về ticketId.
     */
    TicketDetail getTicketDetailById(Long ticketId, Long detailId);
    /** Giống V1 nhưng trả về null khi không tìm thấy (để cache được giá trị null). */
    TicketDetail getTicketDetailByIdV2(Long ticketId, Long detailId);

    List<TicketDetail> getTicketDetailsByTicketId(Long ticketId);
}
