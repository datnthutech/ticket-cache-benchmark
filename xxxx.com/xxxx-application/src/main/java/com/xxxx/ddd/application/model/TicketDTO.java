package com.xxxx.ddd.application.model;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.time.LocalDateTime;
import java.util.List;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class TicketDTO {
    private Long id;
    private String name;
    private String desc;
    private LocalDateTime startTime;
    private LocalDateTime endTime;
    private String status;
    private Boolean onSale;
    /** null khi lấy danh sách, có giá trị khi lấy chi tiết 1 ticket */
    private List<TicketDetailDTO> items;
}
