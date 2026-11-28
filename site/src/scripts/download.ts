import { hydrateLatestRelease, hydrateReleaseList } from './release';

export function initDownloads() {
  void hydrateLatestRelease();
  void hydrateReleaseList();
}
