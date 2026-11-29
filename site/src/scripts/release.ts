import { site } from '../data/site';

interface GitHubAsset {
  name: string;
  browser_download_url: string;
}

interface GitHubRelease {
  tag_name: string;
  name: string;
  published_at: string;
  html_url: string;
  body: string;
  assets: GitHubAsset[];
}

const headers = {
  Accept: 'application/vnd.github+json',
};

const stripVersion = (tag: string) => tag.replace(/^v/i, '');

const formatDate = (value: string) => {
  if (!value) return '';
  return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium' }).format(new Date(value));
};

const firstParagraph = (body: string) => {
  const cleaned = body
    .replace(/```[\s\S]*?```/g, '')
    .replace(/[#>*_`-]/g, '')
    .replace(/\s+/g, ' ')
    .trim();
  return cleaned.length > 150 ? `${cleaned.slice(0, 150)}…` : cleaned;
};

const findAsset = (release: GitHubRelease, name: string) =>
  release.assets.find((asset) => asset.name === name) ??
  release.assets.find((asset) => asset.name.endsWith('.pkg'));

const exactAssetURL = (release: GitHubRelease, name: string) =>
  release.assets.find((asset) => asset.name === name)?.browser_download_url ?? '';

const assetURL = (release: GitHubRelease, name: string) => {
  const asset = findAsset(release, name);
  return asset?.browser_download_url ?? '';
};

async function getJSON<T>(url: string): Promise<T | null> {
  try {
    const response = await fetch(url, { headers });
    if (!response.ok) return null;
    return (await response.json()) as T;
  } catch {
    return null;
  }
}

export async function hydrateLatestRelease() {
  const panel = document.querySelector<HTMLElement>('[data-download-panel]');
  if (!panel) return;

  const release = await getJSON<GitHubRelease>(site.releaseApi);
  if (!release) return;

  const version = stripVersion(release.tag_name);
  const pkg = assetURL(release, 'BinERP-macos-universal.pkg');
  const sha = assetURL(release, 'BinERP-macos-universal.pkg.sha256');

  document.querySelectorAll<HTMLElement>('[data-release-version]').forEach((node) => {
    node.textContent = version;
  });
  document.querySelectorAll<HTMLElement>('[data-release-tag]').forEach((node) => {
    node.textContent = release.tag_name;
  });
  document.querySelectorAll<HTMLElement>('[data-release-date]').forEach((node) => {
    node.textContent = formatDate(release.published_at);
  });
  document.querySelectorAll<HTMLAnchorElement>('[data-release-link]').forEach((node) => {
    node.href = release.html_url;
  });
  if (pkg) {
    document.querySelectorAll<HTMLAnchorElement>('[data-pkg-link]').forEach((node) => {
      node.href = pkg;
    });
  }
  if (sha) {
    document.querySelectorAll<HTMLAnchorElement>('[data-sha-link]').forEach((node) => {
      node.href = sha;
    });
  }

  const windowsLinks: Array<[string, string]> = [
    ['[data-win-x64-link]', 'BAIWU-Windows-x64.msi'],
    ['[data-win-arm64-link]', 'BAIWU-Windows-arm64.msi'],
    ['[data-win-x64-sha-link]', 'BAIWU-Windows-x64.msi.sha256'],
    ['[data-win-arm64-sha-link]', 'BAIWU-Windows-arm64.msi.sha256'],
    ['[data-linux-x64-link]', 'BAIWU-Linux-x64.deb'],
    ['[data-linux-arm64-link]', 'BAIWU-Linux-arm64.deb'],
    ['[data-linux-x64-sha-link]', 'BAIWU-Linux-x64.deb.sha256'],
    ['[data-linux-arm64-sha-link]', 'BAIWU-Linux-arm64.deb.sha256'],
  ];
  for (const [selector, assetName] of windowsLinks) {
    const url = exactAssetURL(release, assetName);
    if (!url) continue;
    document.querySelectorAll<HTMLAnchorElement>(selector).forEach((node) => {
      node.href = url;
    });
  }
}

export async function hydrateReleaseList() {
  const container = document.querySelector<HTMLElement>('[data-release-list]');
  if (!container) return;

  const releases = await getJSON<GitHubRelease[]>(site.releasesApi);
  if (!releases || releases.length === 0) return;

  const fragment = document.createDocumentFragment();
  for (const [index, release] of releases.entries()) {
    const item = document.createElement('article');
    item.className = 'release-item';

    const head = document.createElement('div');
    head.className = 'release-head';
    const title = document.createElement('h2');
    title.textContent = `v${stripVersion(release.tag_name)} `;
    if (index === 0) {
      const badge = document.createElement('span');
      badge.className = 'release-tag';
      badge.textContent = 'latest';
      title.append(badge);
    }
    const time = document.createElement('time');
    time.dateTime = release.published_at;
    time.textContent = formatDate(release.published_at);
    head.append(title, time);

    const summary = document.createElement('p');
    summary.className = 'release-summary';
    summary.textContent = firstParagraph(release.body || release.name || '');

    const links = document.createElement('div');
    links.className = 'release-links';
    const releaseLink = document.createElement('a');
    releaseLink.href = release.html_url;
    releaseLink.target = '_blank';
    releaseLink.rel = 'noreferrer';
    releaseLink.textContent = 'Release notes ↗';
    links.append(releaseLink);

    const pkg = assetURL(release, 'BinERP-macos-universal.pkg');
    if (pkg) {
      const pkgLink = document.createElement('a');
      pkgLink.href = pkg;
      pkgLink.textContent = '下载 pkg ↓';
      links.append(pkgLink);
    }
    const sha = assetURL(release, 'BinERP-macos-universal.pkg.sha256');
    if (sha) {
      const shaLink = document.createElement('a');
      shaLink.href = sha;
      shaLink.textContent = 'SHA-256';
      links.append(shaLink);
    }

    item.append(head, summary, links);
    fragment.append(item);
  }
  container.replaceChildren(fragment);
}
