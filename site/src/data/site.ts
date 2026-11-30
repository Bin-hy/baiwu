export const site = {
  name: '百务',
  nameEn: 'BAIWU',
  slogan: '百务归一，经营有序。',
  description:
    '百务是面向企业的统一网络与业务工作台，当前提供 EasyTier 企业网络接入，未来扩展 ERP 业务能力。',
  url: 'https://www.baiwu.gataccay.com',
  github: 'https://github.com/Bin-hy/baiwu',
  releases: 'https://github.com/Bin-hy/baiwu/releases',
  latestRelease: 'https://github.com/Bin-hy/baiwu/releases/latest',
  admin: 'https://baiwu.gataccay.com/admin/',
  pkgLatest:
    'https://github.com/Bin-hy/baiwu/releases/latest/download/BinERP-macos-universal.pkg',
  shaLatest:
    'https://github.com/Bin-hy/baiwu/releases/latest/download/BinERP-macos-universal.pkg.sha256',
  windowsX64Latest:
    'https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-x64.msi',
  windowsArm64Latest:
    'https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-arm64.msi',
  windowsX64ShaLatest:
    'https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-x64.msi.sha256',
  windowsArm64ShaLatest:
    'https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Windows-arm64.msi.sha256',
  linuxX64Latest:
    'https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-x64.deb',
  linuxArm64Latest:
    'https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-arm64.deb',
  linuxX64ShaLatest:
    'https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-x64.deb.sha256',
  linuxArm64ShaLatest:
    'https://github.com/Bin-hy/baiwu/releases/latest/download/BAIWU-Linux-arm64.deb.sha256',
  releaseApi: 'https://api.github.com/repos/Bin-hy/baiwu/releases/latest',
  releasesApi: 'https://api.github.com/repos/Bin-hy/baiwu/releases?per_page=6',
} as const;

export const nav = [
  { label: '产品', href: '/product/' },
  { label: '方案', href: '/solutions/' },
  { label: '安全与架构', href: '/security/' },
  { label: '快速开始', href: '/start/' },
  { label: 'EasyTier 2.7', href: '/easytier/' },
  { label: '更新日志', href: '/changelog/' },
] as const;

export const fallbackRelease = {
  version: '0.6.0',
  tag: 'v0.6.0',
  publishedAt: '2026-11-30',
  releaseURL: 'https://github.com/Bin-hy/baiwu/releases/tag/v0.6.0',
  pkgURL:
    'https://github.com/Bin-hy/baiwu/releases/download/v0.6.0/BinERP-macos-universal.pkg',
  shaURL:
    'https://github.com/Bin-hy/baiwu/releases/download/v0.6.0/BinERP-macos-universal.pkg.sha256',
  windowsX64URL:
    'https://github.com/Bin-hy/baiwu/releases/download/v0.6.0/BAIWU-Windows-x64.msi',
  windowsArm64URL:
    'https://github.com/Bin-hy/baiwu/releases/download/v0.6.0/BAIWU-Windows-arm64.msi',
  windowsX64ShaURL:
    'https://github.com/Bin-hy/baiwu/releases/download/v0.6.0/BAIWU-Windows-x64.msi.sha256',
  windowsArm64ShaURL:
    'https://github.com/Bin-hy/baiwu/releases/download/v0.6.0/BAIWU-Windows-arm64.msi.sha256',
  linuxX64URL:
    'https://github.com/Bin-hy/baiwu/releases/download/v0.6.0/BAIWU-Linux-x64.deb',
  linuxArm64URL:
    'https://github.com/Bin-hy/baiwu/releases/download/v0.6.0/BAIWU-Linux-arm64.deb',
  linuxX64ShaURL:
    'https://github.com/Bin-hy/baiwu/releases/download/v0.6.0/BAIWU-Linux-x64.deb.sha256',
  linuxArm64ShaURL:
    'https://github.com/Bin-hy/baiwu/releases/download/v0.6.0/BAIWU-Linux-arm64.deb.sha256',
} as const;

export const footerLinks = [
  { label: 'GitHub', href: site.github },
  { label: 'Releases', href: site.releases },
  { label: '管理入口', href: site.admin },
] as const;
