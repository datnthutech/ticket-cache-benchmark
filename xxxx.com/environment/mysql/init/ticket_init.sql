-- =====================================================================
-- Database: vetautet
-- Chú ý: script trong /docker-entrypoint-initdb.d CHỈ chạy khi thư mục
--        environment/data/db_data đang TRỐNG (lần khởi tạo đầu tiên).
--        Muốn chạy lại: docker compose down && rm -rf environment/data/db_data
-- =====================================================================
CREATE DATABASE IF NOT EXISTS `vetautet`
       DEFAULT CHARSET = utf8mb4
       COLLATE = utf8mb4_unicode_ci;

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `vetautet`.`ticket` (
    `id` BIGINT(20) NOT NULL AUTO_INCREMENT COMMENT 'Primary key',
    `name` VARCHAR(50) NOT NULL COMMENT 'ticket name',
    `desc` TEXT COMMENT 'ticket description',
    `start_time` DATETIME NOT NULL COMMENT 'ticket sale start time',
    `end_time` DATETIME NOT NULL COMMENT 'ticket sale end time',
    `status` INT(11) NOT NULL DEFAULT 0 COMMENT 'ticket sale activity status', -- 0: deactive, 1: active, 2: closed
    `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Last update time',
    `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Creation time',

    PRIMARY KEY (`id`),
    KEY `idx_end_time` (`end_time`), -- Very high query runtime
    KEY `idx_start_time` (`start_time`), -- Very high query runtime
    KEY `idx_status` (`status`) -- Very high query runtime
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = 'ticket table';

CREATE TABLE IF NOT EXISTS `vetautet`.`ticket_item` (
    `id` BIGINT(20) NOT NULL AUTO_INCREMENT COMMENT 'Primary key',
    `name` VARCHAR(50) NOT NULL COMMENT 'Ticket title',
    `description` TEXT COMMENT 'Ticket description',
    `stock_initial` INT(11) NOT NULL DEFAULT 0 COMMENT 'Initial stock quantity',
    `stock_available` INT(11) NOT NULL DEFAULT 0 COMMENT 'Current available stock (e.g., 900 tick',
    `is_stock_prepared` BOOLEAN NOT NULL DEFAULT 0 COMMENT 'Indicates if stock is pre-warmed (0/1',
    `price_original` BIGINT(20) NOT NULL COMMENT 'Original ticket price', -- Giá gốc: ví dụ: 100K,
    `price_flash` BIGINT(20) NOT NULL COMMENT 'Discounted price during flash sale', -- Giảm giá khi flash sale
    `sale_start_time` DATETIME NOT NULL COMMENT 'Flash sale start time',
    `sale_end_time` DATETIME NOT NULL COMMENT 'Flash sale end time',
    `status` INT(11) NOT NULL DEFAULT 0 COMMENT 'Ticket status (e.g., active/inactive)', -- 0: inactive, 1: active, 2: closed
    `activity_id` BIGINT(20) NOT NULL COMMENT 'ID of associated activity', -- ID của hoạt động (= ticket.id)
    `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Timestamp of the last update',
    `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Creation timestamp',
    PRIMARY KEY (`id`),
    KEY `idx_end_time` (`sale_end_time`),
    KEY `idx_start_time` (`sale_start_time`),
    KEY `idx_status` (`status`),
    KEY `idx_activity_id` (`activity_id`) -- Lookup item theo ticket (GET /ticket/{id})
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = 'Table for ticket items';

USE `vetautet`;

-- =====================================================================
-- PHẦN 1: DATA TEST THỦ CÔNG - mỗi dòng là 1 case nghiệp vụ rõ ràng
-- Thời gian dùng NOW() +/- INTERVAL để các case luôn đúng nghĩa
-- (đang bán / sắp bán / đã kết thúc) bất kể ngày bạn chạy docker.
-- =====================================================================

-- ---------------------------------------------------------------------
-- 1.1 TICKET (activity / sự kiện bán vé)  id 1 -> 15
-- ---------------------------------------------------------------------
INSERT INTO `ticket` (`id`, `name`, `desc`, `start_time`, `end_time`, `status`, `updated_at`, `created_at`) VALUES
-- CASE 1: Đang mở bán, active                       -> happy path
(1,  'Vé tàu Tết 2027 - Bắc Nam',      'Đợt mở bán vé tàu Tết Nguyên Đán 2027 tuyến Hà Nội - Sài Gòn',
     DATE_SUB(NOW(), INTERVAL 1 DAY),   DATE_ADD(NOW(), INTERVAL 30 DAY),  1, NOW(), DATE_SUB(NOW(), INTERVAL 7 DAY)),
-- CASE 2: Đang mở bán, active, nhiều item (dùng test list items)
(2,  'Vé tàu Tết 2027 - Hà Nội Vinh',  'Tuyến ngắn, nhiều loại ghế, nhiều khung giờ',
     DATE_SUB(NOW(), INTERVAL 2 HOUR),  DATE_ADD(NOW(), INTERVAL 15 DAY),  1, NOW(), DATE_SUB(NOW(), INTERVAL 5 DAY)),
-- CASE 3: Sắp mở bán (start_time ở tương lai), active
(3,  'Vé tàu hè 2027 - Đà Nẵng',       'Chưa tới giờ mở bán - test case upcoming',
     DATE_ADD(NOW(), INTERVAL 10 DAY),  DATE_ADD(NOW(), INTERVAL 40 DAY),  1, NOW(), DATE_SUB(NOW(), INTERVAL 1 DAY)),
-- CASE 4: Đã kết thúc (end_time ở quá khứ), closed
(4,  'Vé tàu Tết 2026 - Bắc Nam',      'Sự kiện năm cũ đã đóng',
     DATE_SUB(NOW(), INTERVAL 300 DAY), DATE_SUB(NOW(), INTERVAL 270 DAY), 2, DATE_SUB(NOW(), INTERVAL 270 DAY), DATE_SUB(NOW(), INTERVAL 320 DAY)),
-- CASE 5: Đang trong khung giờ nhưng bị deactive (admin tạm khoá)
(5,  'Vé tàu Sài Gòn - Nha Trang',     'Trong thời gian bán nhưng status = 0 (tạm khoá)',
     DATE_SUB(NOW(), INTERVAL 3 DAY),   DATE_ADD(NOW(), INTERVAL 3 DAY),   0, NOW(), DATE_SUB(NOW(), INTERVAL 10 DAY)),
-- CASE 6: desc = NULL
(6,  'Vé tàu Huế - Đà Nẵng',           NULL,
     DATE_SUB(NOW(), INTERVAL 1 DAY),   DATE_ADD(NOW(), INTERVAL 5 DAY),   1, NOW(), DATE_SUB(NOW(), INTERVAL 2 DAY)),
-- CASE 7: desc = chuỗi rỗng
(7,  'Vé tàu Hải Phòng - Hà Nội',      '',
     DATE_SUB(NOW(), INTERVAL 1 DAY),   DATE_ADD(NOW(), INTERVAL 5 DAY),   1, NOW(), DATE_SUB(NOW(), INTERVAL 2 DAY)),
-- CASE 8: name đúng 50 ký tự (biên VARCHAR(50))
(8,  'ABCDEFGHIJKLMNOPQRSTUVWXYZ-abcdefghijklmnopqrstuvw', 'Test biên độ dài tên = 50 ký tự',
     DATE_SUB(NOW(), INTERVAL 1 DAY),   DATE_ADD(NOW(), INTERVAL 5 DAY),   1, NOW(), DATE_SUB(NOW(), INTERVAL 2 DAY)),
-- CASE 9: desc rất dài (TEXT lớn) - test payload / serialize
(9,  'Vé tàu Lào Cai - Sa Pa',         REPEAT('Mô tả rất dài để test payload lớn. ', 200),
     DATE_SUB(NOW(), INTERVAL 1 DAY),   DATE_ADD(NOW(), INTERVAL 20 DAY),  1, NOW(), DATE_SUB(NOW(), INTERVAL 2 DAY)),
-- CASE 10: Ký tự đặc biệt / emoji / HTML (test escape, XSS, utf8mb4)
(10, 'Vé <b>VIP</b> & "đặc biệt" 🎉🚆', '<script>alert(1)</script> \' OR 1=1 -- ; emoji 🧧🎆',
     DATE_SUB(NOW(), INTERVAL 1 DAY),   DATE_ADD(NOW(), INTERVAL 10 DAY),  1, NOW(), DATE_SUB(NOW(), INTERVAL 2 DAY)),
-- CASE 11: Khung bán siêu ngắn (flash sale 1 giờ, đang diễn ra)
(11, 'Flash sale 1 giờ - Tết 2027',    'Khung giờ vàng: chỉ bán trong 1 giờ',
     DATE_SUB(NOW(), INTERVAL 10 MINUTE), DATE_ADD(NOW(), INTERVAL 50 MINUTE), 1, NOW(), NOW()),
-- CASE 12: Sắp kết thúc trong vài phút (test edge thời gian)
(12, 'Sắp đóng bán - còn 5 phút',      'end_time gần NOW()',
     DATE_SUB(NOW(), INTERVAL 5 DAY),   DATE_ADD(NOW(), INTERVAL 5 MINUTE), 1, NOW(), DATE_SUB(NOW(), INTERVAL 6 DAY)),
-- CASE 13: Dữ liệu lỗi: start_time > end_time (test validate)
(13, 'Dữ liệu lỗi - start > end',      'start_time lớn hơn end_time - dùng test validate',
     DATE_ADD(NOW(), INTERVAL 5 DAY),   DATE_SUB(NOW(), INTERVAL 5 DAY),   0, NOW(), NOW()),
-- CASE 14: Ticket không có item nào (GET /ticket/14 -> items = [])
(14, 'Sự kiện chưa cấu hình vé',       'Không có ticket_item nào',
     DATE_ADD(NOW(), INTERVAL 1 DAY),   DATE_ADD(NOW(), INTERVAL 10 DAY),  0, NOW(), NOW()),
-- CASE 15: Status lạ (99) - test enum/mapping không xác định
(15, 'Status không hợp lệ',            'status = 99 - test mapping unknown',
     DATE_SUB(NOW(), INTERVAL 1 DAY),   DATE_ADD(NOW(), INTERVAL 5 DAY),  99, NOW(), NOW());

-- ---------------------------------------------------------------------
-- 1.2 TICKET_ITEM (loại vé chi tiết của từng ticket)  id 1 -> 30
-- ---------------------------------------------------------------------
INSERT INTO `ticket_item` (`id`, `name`, `description`, `stock_initial`, `stock_available`, `is_stock_prepared`,
                           `price_original`, `price_flash`, `sale_start_time`, `sale_end_time`, `status`, `activity_id`,
                           `updated_at`, `created_at`) VALUES
-- ===== Ticket 1: happy path =====
-- CASE 1: Còn vé, đã warm-up stock, đang bán
(1,  'Ghế ngồi mềm điều hoà',  'SE1 - toa 5, ghế mềm',            1000, 1000, 1,  1200000,  900000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 30 DAY), 1, 1, NOW(), DATE_SUB(NOW(), INTERVAL 7 DAY)),
-- CASE 2: Đã bán một phần
(2,  'Giường nằm khoang 6',    'SE1 - toa 8, khoang 6 giường',     500,  320, 1,  1600000, 1300000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 30 DAY), 1, 1, NOW(), DATE_SUB(NOW(), INTERVAL 7 DAY)),
-- CASE 3: Hết vé (stock_available = 0)
(3,  'Giường nằm khoang 4 VIP','SE1 - toa 10, khoang 4 VIP',       100,    0, 1,  2500000, 1990000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 30 DAY), 1, 1, NOW(), DATE_SUB(NOW(), INTERVAL 7 DAY)),
-- CASE 4: Còn đúng 1 vé (race condition / oversell test)
(4,  'Ghế cứng',               'SE1 - toa 1, chỉ còn 1 vé',        200,    1, 1,   600000,  450000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 30 DAY), 1, 1, NOW(), DATE_SUB(NOW(), INTERVAL 7 DAY)),
-- CASE 5: Stock CHƯA được warm-up lên cache (is_stock_prepared = 0)
(5,  'Ghế phụ',                'Stock chưa được prepare lên Redis', 300,  300, 0,   400000,  300000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 30 DAY), 1, 1, NOW(), DATE_SUB(NOW(), INTERVAL 7 DAY)),

-- ===== Ticket 2: nhiều item, nhiều khung giờ =====
-- CASE 6: Khung giờ sáng - đang bán
(6,  'SE19 06:00 - Ghế mềm',   'Khung giờ sáng',                   800,  650, 1,   500000,  399000,
     DATE_SUB(NOW(), INTERVAL 2 HOUR), DATE_ADD(NOW(), INTERVAL 15 DAY), 1, 2, NOW(), DATE_SUB(NOW(), INTERVAL 5 DAY)),
-- CASE 7: Khung giờ trưa - flash sale chưa bắt đầu
(7,  'SE19 12:00 - Ghế mềm',   'Flash sale bắt đầu sau 2 giờ',     800,  800, 1,   500000,  299000,
     DATE_ADD(NOW(), INTERVAL 2 HOUR), DATE_ADD(NOW(), INTERVAL 15 DAY), 1, 2, NOW(), DATE_SUB(NOW(), INTERVAL 5 DAY)),
-- CASE 8: Khung giờ tối - flash sale đã kết thúc
(8,  'SE19 20:00 - Ghế mềm',   'Flash sale đã kết thúc',           800,  120, 1,   500000,  350000,
     DATE_SUB(NOW(), INTERVAL 5 DAY), DATE_SUB(NOW(), INTERVAL 1 HOUR), 2, 2, NOW(), DATE_SUB(NOW(), INTERVAL 5 DAY)),
-- CASE 9: Item inactive trong ticket active
(9,  'SE19 23:00 - Giường',    'Item bị tắt (status=0)',           400,  400, 0,   900000,  700000,
     DATE_SUB(NOW(), INTERVAL 2 HOUR), DATE_ADD(NOW(), INTERVAL 15 DAY), 0, 2, NOW(), DATE_SUB(NOW(), INTERVAL 5 DAY)),
-- CASE 10: Giá flash = giá gốc (không giảm)
(10, 'SE19 - Toa hàng ghế',    'price_flash = price_original',     100,  100, 1,   300000,  300000,
     DATE_SUB(NOW(), INTERVAL 2 HOUR), DATE_ADD(NOW(), INTERVAL 15 DAY), 1, 2, NOW(), DATE_SUB(NOW(), INTERVAL 5 DAY)),
-- CASE 11: Vé miễn phí (price = 0)
(11, 'Vé trẻ em dưới 6 tuổi',  'Miễn phí - price = 0',             50,    50, 1,        0,       0,
     DATE_SUB(NOW(), INTERVAL 2 HOUR), DATE_ADD(NOW(), INTERVAL 15 DAY), 1, 2, NOW(), DATE_SUB(NOW(), INTERVAL 5 DAY)),
-- CASE 12: Dữ liệu lỗi: price_flash > price_original
(12, 'Dữ liệu lỗi - giá flash cao','price_flash > price_original', 100,  100, 1,   300000,  500000,
     DATE_SUB(NOW(), INTERVAL 2 HOUR), DATE_ADD(NOW(), INTERVAL 15 DAY), 1, 2, NOW(), DATE_SUB(NOW(), INTERVAL 5 DAY)),

-- ===== Ticket 3: sắp mở bán =====
-- CASE 13: Upcoming, chưa warm-up
(13, 'Đà Nẵng - Ghế mềm',      'Chưa tới giờ bán',                 600,  600, 0,   700000,  490000,
     DATE_ADD(NOW(), INTERVAL 10 DAY), DATE_ADD(NOW(), INTERVAL 40 DAY), 1, 3, NOW(), DATE_SUB(NOW(), INTERVAL 1 DAY)),
-- CASE 14: Upcoming, đã warm-up trước
(14, 'Đà Nẵng - Giường nằm',   'Chưa tới giờ bán, stock đã prepare', 300, 300, 1,  1100000,  880000,
     DATE_ADD(NOW(), INTERVAL 10 DAY), DATE_ADD(NOW(), INTERVAL 40 DAY), 1, 3, NOW(), DATE_SUB(NOW(), INTERVAL 1 DAY)),

-- ===== Ticket 4: đã kết thúc =====
-- CASE 15: Closed, bán hết
(15, 'Tết 2026 - Ghế mềm',     'Năm cũ - bán hết',                 1000,   0, 1,  1100000,  850000,
     DATE_SUB(NOW(), INTERVAL 300 DAY), DATE_SUB(NOW(), INTERVAL 270 DAY), 2, 4, DATE_SUB(NOW(), INTERVAL 270 DAY), DATE_SUB(NOW(), INTERVAL 320 DAY)),
-- CASE 16: Closed, còn tồn vé
(16, 'Tết 2026 - Giường nằm',  'Năm cũ - còn tồn',                 500,   37, 1,  1500000, 1200000,
     DATE_SUB(NOW(), INTERVAL 300 DAY), DATE_SUB(NOW(), INTERVAL 270 DAY), 2, 4, DATE_SUB(NOW(), INTERVAL 270 DAY), DATE_SUB(NOW(), INTERVAL 320 DAY)),

-- ===== Ticket 5: ticket bị khoá nhưng item active =====
-- CASE 17: Item active nằm trong ticket inactive (test ràng buộc cha-con)
(17, 'SG-NT - Ghế mềm',        'Ticket cha đang status = 0',       400,  400, 1,   450000,  350000,
     DATE_SUB(NOW(), INTERVAL 3 DAY), DATE_ADD(NOW(), INTERVAL 3 DAY), 1, 5, NOW(), DATE_SUB(NOW(), INTERVAL 10 DAY)),

-- ===== Ticket 6, 7: description NULL / rỗng =====
-- CASE 18: description NULL
(18, 'Huế - ĐN Ghế mềm',       NULL,                                200,  200, 1,   150000,  120000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 5 DAY), 1, 6, NOW(), DATE_SUB(NOW(), INTERVAL 2 DAY)),
-- CASE 19: description rỗng
(19, 'HP - HN Ghế cứng',       '',                                  200,  150, 1,   100000,   80000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 5 DAY), 1, 7, NOW(), DATE_SUB(NOW(), INTERVAL 2 DAY)),

-- ===== Ticket 8, 9, 10: biên / payload / ký tự đặc biệt =====
-- CASE 20: name đúng 50 ký tự
(20, '01234567890123456789012345678901234567890123456789', 'Biên độ dài name = 50', 10, 10, 1, 100000, 90000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 5 DAY), 1, 8, NOW(), DATE_SUB(NOW(), INTERVAL 2 DAY)),
-- CASE 21: description rất dài
(21, 'Sa Pa - Toa du lịch',    REPEAT('Toa du lịch cao cấp, có phục vụ ăn uống. ', 150), 60, 45, 1, 3500000, 2990000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 20 DAY), 1, 9, NOW(), DATE_SUB(NOW(), INTERVAL 2 DAY)),
-- CASE 22: Ký tự đặc biệt / emoji / SQL-injection string
(22, 'VIP 🎉 <i>Toa</i> & "Khoang"', '\'; DROP TABLE ticket; -- 🧨 <img src=x onerror=alert(1)>', 20, 20, 1, 9999000, 7777000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 10 DAY), 1, 10, NOW(), DATE_SUB(NOW(), INTERVAL 2 DAY)),

-- ===== Ticket 11: flash sale 1 giờ - hot item =====
-- CASE 23: Hot item stock lớn (load test / monitor)
(23, 'Flash 1h - Ghế mềm 9K',  'Hot deal - dùng cho load test',    100000, 100000, 1, 1200000, 9000,
     DATE_SUB(NOW(), INTERVAL 10 MINUTE), DATE_ADD(NOW(), INTERVAL 50 MINUTE), 1, 11, NOW(), NOW()),
-- CASE 24: Hot item stock nhỏ (dễ hết vé)
(24, 'Flash 1h - Giường 99K',  'Hot deal - stock rất ít',          10,     3, 1, 1600000, 99000,
     DATE_SUB(NOW(), INTERVAL 10 MINUTE), DATE_ADD(NOW(), INTERVAL 50 MINUTE), 1, 11, NOW(), NOW()),

-- ===== Ticket 12: sắp đóng =====
-- CASE 25: Còn 5 phút
(25, 'Sắp đóng - Ghế mềm',     'sale_end_time = NOW() + 5 phút',   300,   12, 1,   500000,  400000,
     DATE_SUB(NOW(), INTERVAL 5 DAY), DATE_ADD(NOW(), INTERVAL 5 MINUTE), 1, 12, NOW(), DATE_SUB(NOW(), INTERVAL 6 DAY)),

-- ===== Ticket 13: dữ liệu lỗi =====
-- CASE 26: sale_start_time > sale_end_time
(26, 'Lỗi thời gian item',     'sale_start > sale_end',            100,  100, 0,   200000,  150000,
     DATE_ADD(NOW(), INTERVAL 5 DAY), DATE_SUB(NOW(), INTERVAL 5 DAY), 0, 13, NOW(), NOW()),
-- CASE 27: stock_available > stock_initial (dữ liệu bẩn)
(27, 'Lỗi tồn kho',            'stock_available > stock_initial',  100,  150, 1,   200000,  150000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 5 DAY), 1, 13, NOW(), NOW()),
-- CASE 28: stock âm (dữ liệu bẩn do oversell)
(28, 'Lỗi oversell',           'stock_available < 0',              100,   -2, 1,   200000,  150000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 5 DAY), 1, 13, NOW(), NOW()),

-- ===== Ticket 15: status lạ =====
-- CASE 29: Item status = 99
(29, 'Item status lạ',         'status = 99',                      100,  100, 1,   200000,  150000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 5 DAY), 99, 15, NOW(), NOW()),

-- ===== Item mồ côi =====
-- CASE 30: activity_id trỏ tới ticket KHÔNG tồn tại (không có FK) -> GET /ticket/9999/detail/30 vẫn 200, GET /ticket/9999 -> 404
(30, 'Item mồ côi',            'activity_id = 9999 không tồn tại', 100,  100, 1,   200000,  150000,
     DATE_SUB(NOW(), INTERVAL 1 DAY), DATE_ADD(NOW(), INTERVAL 5 DAY), 1, 9999, NOW(), NOW());


-- =====================================================================
-- PHẦN 2: DATA HÀNG LOẠT (bulk) - dùng cho load test + quan sát monitor
--   - 1.000 ticket   (id 1001 -> 2000)
--   - 5.000 ticket_item (id 10001 -> 15000), mỗi ticket 5 item
-- Dùng recursive CTE của MySQL 8.
-- =====================================================================
SET SESSION cte_max_recursion_depth = 10000;

INSERT INTO `ticket` (`id`, `name`, `desc`, `start_time`, `end_time`, `status`, `updated_at`, `created_at`)
WITH RECURSIVE seq (n) AS (
    SELECT 1
    UNION ALL
    SELECT n + 1 FROM seq WHERE n < 1000
)
SELECT
    1000 + n                                                        AS id,
    CONCAT('Bulk ticket #', LPAD(n, 4, '0'))                        AS name,
    CONCAT('Ticket sinh tự động số ', n, ' - nhóm ', n % 3)         AS `desc`,
    -- n % 3 = 0: đã kết thúc | 1: đang bán | 2: sắp bán
    CASE n % 3
        WHEN 0 THEN DATE_SUB(NOW(), INTERVAL (60 + n % 30) DAY)
        WHEN 1 THEN DATE_SUB(NOW(), INTERVAL (n % 48) HOUR)
        ELSE        DATE_ADD(NOW(), INTERVAL (1 + n % 20) DAY)
    END                                                             AS start_time,
    CASE n % 3
        WHEN 0 THEN DATE_SUB(NOW(), INTERVAL (1 + n % 30) DAY)
        WHEN 1 THEN DATE_ADD(NOW(), INTERVAL (1 + n % 30) DAY)
        ELSE        DATE_ADD(NOW(), INTERVAL (25 + n % 20) DAY)
    END                                                             AS end_time,
    CASE n % 3 WHEN 0 THEN 2 WHEN 1 THEN 1 ELSE IF(n % 2 = 0, 1, 0) END AS status,
    NOW()                                                           AS updated_at,
    DATE_SUB(NOW(), INTERVAL (n % 90) DAY)                          AS created_at
FROM seq;

INSERT INTO `ticket_item` (`id`, `name`, `description`, `stock_initial`, `stock_available`, `is_stock_prepared`,
                           `price_original`, `price_flash`, `sale_start_time`, `sale_end_time`, `status`, `activity_id`,
                           `updated_at`, `created_at`)
WITH RECURSIVE seq (n) AS (
    SELECT 1
    UNION ALL
    SELECT n + 1 FROM seq WHERE n < 5000
)
SELECT
    10000 + s.n                                                     AS id,
    CONCAT('Bulk item #', LPAD(s.n, 5, '0'), ' - ',
           ELT(1 + s.n % 5, 'Ghế cứng', 'Ghế mềm', 'Giường K6', 'Giường K4', 'VIP'))     AS name,
    CONCAT('Item sinh tự động cho ticket ', t.id)                   AS description,
    (1 + s.n % 10) * 100                                            AS stock_initial,
    -- ~10% item đã hết vé để test sold-out
    IF(s.n % 10 = 0, 0, ((1 + s.n % 10) * 100) - (s.n % 97))        AS stock_available,
    IF(s.n % 4 = 0, 0, 1)                                           AS is_stock_prepared,
    (1 + s.n % 5) * 200000                                          AS price_original,
    ROUND((1 + s.n % 5) * 200000 * (0.5 + (s.n % 5) / 10))          AS price_flash,
    t.start_time                                                    AS sale_start_time,
    t.end_time                                                      AS sale_end_time,
    t.status                                                        AS status,
    t.id                                                            AS activity_id,
    NOW()                                                           AS updated_at,
    t.created_at                                                    AS created_at
FROM seq s
JOIN `ticket` t ON t.id = 1000 + CEIL(s.n / 5);

-- Reset AUTO_INCREMENT để insert mới không đụng id đã dùng
ALTER TABLE `ticket`      AUTO_INCREMENT = 2001;
ALTER TABLE `ticket_item` AUTO_INCREMENT = 15001;
