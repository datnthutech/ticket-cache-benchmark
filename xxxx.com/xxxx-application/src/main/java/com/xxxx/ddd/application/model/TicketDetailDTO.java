package com.xxxx.ddd.application.model;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.time.LocalDateTime;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class TicketDetailDTO {
    private Long id;
    private Long ticketId;
    private String name;
    private String description;
    private Integer stockInitial;
    private Integer stockAvailable;
    private Boolean isStockPrepared;
    private Long priceOriginal;
    private Long priceFlash;
    private LocalDateTime saleStartTime;
    private LocalDateTime saleEndTime;
    private String status;
    private Boolean soldOut;
    private Boolean onSale;
}
