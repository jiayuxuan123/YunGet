# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Chinese-speaking Android users who receive or collect cloud-drive share links and need to turn them into reliable local files. They often work with folders, large files, constrained mobile networks, and cloud-drive accounts that must stay on their own device. Plugin authors are a secondary audience.

## Product Purpose

YunGet resolves supported cloud-drive share links on the phone, lets the user inspect and select remote files, and hands the selected sources to its built-in TurboDL engine for resumable multi-connection download. The website should explain that workflow, provide a trustworthy APK download, and make privacy, platform support, plugins, and troubleshooting clear.

## Positioning

The parsing and download path runs through the user's device instead of a central YunGet transfer server. Parsers are updateable JavaScript plugins, while the download engine remains a reusable Kotlin/JVM SDK.

## Operating Context

Users paste a share link or share text, complete a platform login when the source requires it, browse a directory or select files, and start one or more downloads. Current releases ship both Android APKs (universal + 3 ABI splits) and Windows x64 desktop builds (installer, portable ZIP, and Manifest V3 browser extension). The official plugin source and release metadata are maintained in separate GitHub repositories.

## Capabilities and Constraints

- Current release facts come from `website/data/releases.json` (auto-refreshed by `website/refresh_releases.py`); the website must not hardcode a stale version.
- Android 7.0/API 24+ and Windows 10/11 x64 are supported and downloadable. macOS and Linux remain planned, not downloadable.
- Both Android and Windows share the unified C++20 TurboDL native engine (version read dynamically from `app/build.gradle.kts`).
- The current app supports 17 mainstream cloud-drive platforms (see `website/content.py` `PLATFORMS` and `README.md`).
- Full directory browsing and direct-link extraction can require a platform login. The website uses one consistent behavioral statement rather than inventing a broader claim.
- Official plugin support on Android is JavaScript-only; native plugins are disabled. The fetched official plugin index is authoritative for installed marketplace content.
- Download artifacts include 4 Android APKs (universal, arm64-v8a, armeabi-v7a, x86_64), Windows x64 NSIS installer, Windows x64 portable ZIP, and the YunGet Link Helper browser extension ZIP.
- Website build is an existing Python standard-library static generator writing to `docs/`; deployed to `https://yunget.yunl.us.ci/`.

## Brand Commitments

The product name is “云取 YunGet”. The project is open source under AGPL-3.0. The voice is direct, technical, and Chinese-first. The product boundary explicitly excludes a central transfer proxy and remote collection of account credentials.

## Evidence on Hand

- Release data: `website/data/releases.json`.
- App UI previews: `website/data/screenshots.json` (auto-managed real rendered previews).
- Brand marks and social image: `website/assets/logo-mark.svg`, `website/assets/favicon.svg`, `website/assets/og.png`.
- Official plugin index: sibling `YunGet-Plugins/plugins.json`.
- Download edge mapping and GitHub fallbacks: `website/content.py`.
- Legal and privacy source documents: `docs/PRIVACY.md`, `docs/TERMS.md`, `NOTICE`, `LICENSE`.

No customer testimonials, customer logos, speed claims, or reliability percentages are approved evidence.

## Product Principles

1. Explain the direct-download workflow before listing implementation details.
2. Keep account and download data on the device; never imply a YunGet transfer server exists.
3. State platform support and login requirements precisely, even when the answer is conditional.
4. Make download, checksum, and ABI choices obvious on small screens.
5. Keep parser capabilities updateable without weakening trust or security communication.

## Accessibility & Inclusion

The public site must meet WCAG AA for text contrast, keyboard focus, semantic headings, reduced-motion preferences, 44px touch targets, and readable mobile form controls. FAQ content must remain available without JavaScript.
