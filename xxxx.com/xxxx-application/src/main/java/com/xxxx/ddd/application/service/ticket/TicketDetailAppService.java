package com.xxxx.ddd.application.service.ticket;

import com.xxxx.ddd.application.model.TicketDTO;
import com.xxxx.ddd.application.model.TicketDetailDTO;

import java.util.List;

public interface TicketDetailAppService {

    /** GET /ticket?status=&page=&size= */
    List<TicketDTO> getTickets(Integer status, int page, int size);

    /** GET /ticket/{ticketId} - ticket + danh sách item */
    TicketDTO getTicketById(Long ticketId);

    /** GET /ticket/{ticketId}/detail/{detailId} */
    TicketDetailDTO getTicketDetailById(Long ticketId, Long detailId);

    /** GET /ticket/{ticketId}/detail-v2/{detailId} */
    TicketDetailDTO getTicketDetailByIdV2(Long ticketId, Long detailId);

    /** GET /ticket/{ticketId}/detail-v3/{detailId} */
    TicketDetailDTO getTicketDetailByIdV3(Long ticketId, Long detailId);
}
