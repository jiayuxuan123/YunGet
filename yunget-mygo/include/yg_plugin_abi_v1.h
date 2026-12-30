#ifndef YG_PLUGIN_ABI_V1_H
#define YG_PLUGIN_ABI_V1_H

#ifdef _WIN32
  #define YG_EXPORT __declspec(dllexport)
#else
  #define YG_EXPORT __attribute__((visibility("default")))
#endif

#ifdef __cplusplus
extern "C" {
#endif

#define YG_ABI_VERSION 1

YG_EXPORT int yg_abi_version(void);
YG_EXPORT const char* yg_plugin_id(void);
YG_EXPORT int yg_invoke(const char* op, const char* req_json, char* out_buf, int out_cap);

#ifdef __cplusplus
}
#endif

#endif /* YG_PLUGIN_ABI_V1_H */
