# Experimental Native C-ABI Plugin Template (Desktop Only)

This example implements the minimal `yg_plugin_abi_v1.h` ABI.

## Security Policy

- Experimental C-ABI loading is **disabled by default** and can only be enabled by explicit user confirmation in desktop settings.
- Plugins, `.ygpack` archives, CLI flags, environment variables, and MCP requests cannot override or bypass this gate.
- Every native DLL/so artifact must pass SHA-256 verification, Ed25519 signature verification, and revocation checks before loading.
- Two consecutive crashes automatically persist `safe_mode.flag` and halt extension loading on next cold start.

## Build (Windows via Zig)

```powershell
zig cc -shared -O2 plugin.c -o example_plugin.dll
```
