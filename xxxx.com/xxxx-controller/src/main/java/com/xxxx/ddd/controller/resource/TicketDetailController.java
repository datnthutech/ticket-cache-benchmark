package com.xxxx.ddd.controller.resource;

import com.xxxx.ddd.application.model.TicketDTO;
import com.xxxx.ddd.application.model.TicketDetailDTO;
import com.xxxx.ddd.application.service.ticket.TicketDetailAppService;
import com.xxxx.ddd.controller.model.vo.ResultMessage;
import lombok.RequiredArgsConstructor;
import org.springframework.http.MediaType;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequestMapping("/ticket")
@RequiredArgsConstructor
public class TicketDetailController {

    private final TicketDetailAppService ticketDetailAppService;

    /**
     * Danh sách ticket (phân trang).
     * VD: GET /ticket?status=1&page=0&size=20
     */
    @GetMapping
    public ResultMessage<List<TicketDTO>> getTickets(
            @RequestParam(name = "status", required = false) Integer status,
            @RequestParam(name = "page", defaultValue = "0") int page,
            @RequestParam(name = "size", defaultValue = "20") int size) {
        return ResultMessage.success(ticketDetailAppService.getTickets(status, page, size));
    }

    /**
     * Thông tin ticket + toàn bộ item.
     * VD: GET /ticket/1
     */
    @GetMapping("/{ticketId}")
    public ResultMessage<TicketDTO> getTicket(@PathVariable("ticketId") Long ticketId) {
        return ResultMessage.success(ticketDetailAppService.getTicketById(ticketId));
    }

    /**
     * Chi tiết 1 loại vé.
     * VD: GET /ticket/1/detail/1
     */
    @GetMapping("/{ticketId}/detail/{detailId}")
    public ResultMessage<TicketDetailDTO> getTicketDetail(
            @PathVariable("ticketId") Long ticketId,
            @PathVariable("detailId") Long detailId) {
        return ResultMessage.success(ticketDetailAppService.getTicketDetailById(ticketId, detailId));
    }

    /**
     * Chi tiết 1 loại vé v2.
     * VD: GET /ticket/1/detail/1
     */
    @GetMapping("/{ticketId}/detail-v2/{detailId}")
    public ResultMessage<TicketDetailDTO> getTicketDetailV2(
            @PathVariable("ticketId") Long ticketId,
            @PathVariable("detailId") Long detailId) {
        return ResultMessage.success(ticketDetailAppService.getTicketDetailByIdV2(ticketId, detailId));
    }

    /**
     * Chi tiết 1 loại vé v3: V2 + hot path tối ưu.
     * produces cố định -> Spring bỏ bớt bước content negotiation.
     * VD: GET /ticket/1/detail-v3/1
     */
    @GetMapping(value = "/{ticketId}/detail-v3/{detailId}", produces = MediaType.APPLICATION_JSON_VALUE)
    public ResultMessage<TicketDetailDTO> getTicketDetailV3(
            @PathVariable("ticketId") Long ticketId,
            @PathVariable("detailId") Long detailId) {
        return ResultMessage.success(ticketDetailAppService.getTicketDetailByIdV3(ticketId, detailId));
    }
}
