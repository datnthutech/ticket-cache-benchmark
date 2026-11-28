package com.xxxx.ddd.domain.model.enums;

import java.util.Arrays;

/**
 * Trạng thái của ticket / ticket_item (cột `status` trong DB).
 */
public enum TicketStatus {
    INACTIVE(0),
    ACTIVE(1),
    CLOSED(2),
    UNKNOWN(-1);

    private final int code;

    TicketStatus(int code) {
        this.code = code;
    }

    public int getCode() {
        return code;
    }

    public static TicketStatus fromCode(Integer code) {
        if (code == null) {
            return UNKNOWN;
        }
        return Arrays.stream(values())
                .filter(s -> s.code == code)
                .findFirst()
                .orElse(UNKNOWN);
    }
}
