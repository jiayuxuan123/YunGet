#include "../../include/yg_plugin_abi_v1.h"
#include <stdio.h>
#include <string.h>

int yg_abi_version(void) {
    return YG_ABI_VERSION;
}

const char* yg_plugin_id(void) {
    return "native.example-cabi";
}

int yg_invoke(const char* op, const char* req_json, char* out_buf, int out_cap) {
    if (!op || !out_buf || out_cap <= 0) {
        return -1;
    }
    if (strcmp(op, "ping") == 0) {
        const char* msg = "{\"ok\":true,\"pong\":true}";
        int n = (int)strlen(msg);
        if (n >= out_cap) return -2;
        memcpy(out_buf, msg, (size_t)n + 1);
        return n;
    }
    if (strcmp(op, "echo") == 0) {
        const char* payload = req_json ? req_json : "";
        int n = snprintf(out_buf, (size_t)out_cap, "{\"ok\":true,\"echo\":%s}", payload[0] ? payload : "{}");
        if (n < 0 || n >= out_cap) return -2;
        return n;
    }
    return -3;
}
