# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.6.0] - 2026-11-30

### Added

- Windows 与 Linux 客户端新增应用内更新检查、下载和安装引导，与 macOS 共用后端平台资产配置。
- 三端下载更新时校验 Release 提供的 SHA-256；校验失败不启动安装器。
- macOS 安装后检测安装目录版本并提示重启；Linux 通过 `dpkg-query` 检测已安装版本并提供重启入口。
- 后端 `/api/client/config` 返回 `update_assets` 平台资产映射，保留旧版 macOS 字段。
- CI 校验 pkg/MSI/deb 版本与发布 tag 一致，并增加 Windows 升级保留数据 smoke。

### Changed

- Windows/Linux 构建版本由发布 tag 注入，不再依赖手工同步配置文件。
- Windows MSI 升级保留配置、profile 信任和日志；只有显式完整卸载才清理。
- macOS preinstall 清理历史 `BinERP.app`/`BAIWU.app`，postinstall 刷新 LaunchServices。

### Fixed

- 修复 Windows MSI 升级删除 `%ProgramData%\BAIWU` 导致升级后需要重新信任的问题。
- 修复 Windows 发布包版本不随 tag 更新的问题。

## [0.5.0] - 2026-11-30

### Added

- 新增 Linux 核心客户端：Tauri 2 + Vue 3 UI、Go Helper（systemd，root）和 EasyTier 2.7.1 Linux core。
- Ubuntu 22.04/24.04 的 x64 与 arm64 `.deb`，一次管理员授权安装，日常连接不需要 `sudo`。
- Secret Service 优先的设备密钥/会话存储，缺失时回退到 0600 文件并在 UI 提示。
- Linux 托盘（AppIndicator 尽力而为）、单实例、关窗后台、诊断摘要和日志入口。
- Linux 设备身份：`lnx-` 前缀、`platform=linux`、与 macOS/Windows 相同的 P-256 签名和 profile 契约。
- CI 增加 Linux 构建、测试、deb 组装和 systemd 安装 smoke；Release 增加 Linux x64/arm64 产物。
- 官网下载页增加 Linux 入口、安装说明和 SHA-256 链接。

### Changed

- macOS、Windows、Linux 客户端版本同步到 `0.5.0`。
- Linux 使用 systemd system unit + Unix socket（`SO_PEERCRED` 授权）替代 Windows Service/命名管道。

### Fixed

- Linux 构建脚本在 `set -o pipefail` 下校验 deb 清单时触发 SIGPIPE 的问题。
- Linux deb 在 macOS 绑定挂载上直接构建时的 `dpkg-deb` broken pipe 问题，改为临时目录构建后复制。

### Security

- Helper 使用 `CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW`，日志目录由 tmpfiles 以 setgid 方式创建。
- socket 只允许 root、`sudo`/`adm` 组和当前桌面会话用户；credential 仅通过子进程环境传递。

## [0.4.1] - 2026-11-29

### Fixed

- 修复 Windows 客户端登录成功后误报“登录已过期”的问题，session 与设备密钥写入 Windows Credential Manager。

[Unreleased]: https://github.com/Bin-hy/baiwu/compare/v0.6.0...HEAD
[0.6.0]: https://github.com/Bin-hy/baiwu/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/Bin-hy/baiwu/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/Bin-hy/baiwu/compare/v0.4.0...v0.4.1
