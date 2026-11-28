package com.xxxx.ddd.infrastructure.persistence.entity;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.GeneratedValue;
import jakarta.persistence.GenerationType;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.Getter;
import lombok.Setter;

import java.time.LocalDateTime;

/**
 * JPA mapping cho bảng `vetautet`.`ticket_item`.
 */
@Getter
@Setter
@Entity
@Table(name = "ticket_item")
public class TicketDetailEntity {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "name", nullable = false, length = 50)
    private String name;

    @Column(name = "description", columnDefinition = "TEXT")
    private String description;

    @Column(name = "stock_initial", nullable = false)
    private Integer stockInitial;

    @Column(name = "stock_available", nullable = false)
    private Integer stockAvailable;

    @Column(name = "is_stock_prepared", nullable = false)
    private Boolean isStockPrepared;

    @Column(name = "price_original", nullable = false)
    private Long priceOriginal;

    @Column(name = "price_flash", nullable = false)
    private Long priceFlash;

    @Column(name = "sale_start_time", nullable = false)
    private LocalDateTime saleStartTime;

    @Column(name = "sale_end_time", nullable = false)
    private LocalDateTime saleEndTime;

    @Column(name = "status", nullable = false)
    private Integer status;

    @Column(name = "activity_id", nullable = false)
    private Long activityId;

    @Column(name = "updated_at", nullable = false)
    private LocalDateTime updatedAt;

    @Column(name = "created_at", nullable = false)
    private LocalDateTime createdAt;
}
