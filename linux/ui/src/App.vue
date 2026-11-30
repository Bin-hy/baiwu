<script setup lang="ts">
import { invoke } from "@tauri-apps/api/core";
import { listen, type UnlistenFn } from "@tauri-apps/api/event";
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

interface Session {
  username: string;
  email: string;
  backend: string;
}
interface Service {
  running: boolean;
  ready: boolean;
  pid?: number;
  version?: string;
  error?: string;
}
interface Status {
  deviceId: string;
  status: string;
  networkId?: string;
  ipv4?: string;
  credentialExpiresAt?: number;
  lastSeenAt?: number;
  service: Service;
}
interface Bootstrap {
  backend: string;
  session?: Session;
  status?: Status;
  service: Service;
}
interface CommandError {
  code?: string;
  message?: string;
}
interface UpdateView {
  current_version: string;
  latest_version: string;
  notes?: string;
  release_url?: string;
}

const booting = ref(true);
const busy = ref(false);
const signingIn = ref(false);
const session = ref<Session>();
const status = ref<Status>();
const service = ref<Service>({ running: false, ready: false });
const backend = ref("");
const backendDraft = ref("");
const error = ref("");
const trustMismatch = ref(false);
const settingsOpen = ref(false);
const storageMode = ref<"secret_service" | "file" | "">("");
const trayAvailable = ref(true);
const copyState = ref("");
const appVersion = ref("");
const updateInfo = ref<UpdateView>();
const updateError = ref("");
const updateChecking = ref(false);
const updateDownloading = ref(false);
const pendingVersion = ref("");
let pollTimer: number | undefined;
let updateTimer: number | undefined;
let unlistenTray: UnlistenFn | undefined;
let unlistenFocus: UnlistenFn | undefined;

const connected = computed(() => Boolean(status.value?.ipv4 && status.value.service.running && status.value.service.ready));
const connecting = computed(() => Boolean(status.value?.service.running && !status.value.service.ready));
const displayBackend = computed(() => backend.value.replace(/^https?:\/\//, ""));
const diagnosticSummary = computed(() =>
  [
    "百务 Linux 客户端诊断",
    `后端: ${backend.value || "未配置"}`,
    `设备 ID: ${status.value?.deviceId ?? "—"}`,
    `服务版本: ${service.value.version ?? "未连接"}`,
    `服务状态: ${service.value.running ? (service.value.ready ? "就绪" : "同步中") : "未运行"}`,
    `凭据存储: ${storageMode.value === "file" ? "0600 文件降级" : "Secret Service"}`,
    `托盘: ${trayAvailable.value ? "可用" : "不可用"}`,
    `最近错误: ${error.value || "—"}`,
  ].join("\n"),
);

function messageOf(err: unknown): { code: string; message: string } {
  if (typeof err === "string") return { code: "", message: err };
  const value = err as CommandError;
  return { code: value?.code ?? "", message: value?.message ?? "操作失败，请重试" };
}

function formatTime(value?: number): string {
  if (!value) return "—";
  return new Date(value * 1000).toLocaleString("zh-CN", { hour12: false });
}

function statusText(): string {
  if (connecting.value) return "正在连接";
  if (connected.value) return "已连接";
  if (status.value?.status === "disabled") return "已禁用";
  return "未连接";
}

function applyStatus(value?: Status) {
  status.value = value;
  service.value = value?.service ?? { running: false, ready: false };
}

async function bootstrap() {
  booting.value = true;
  error.value = "";
  try {
    const view = await invoke<Bootstrap>("bootstrap");
    backend.value = view.backend;
    backendDraft.value = view.backend;
    session.value = view.session;
    service.value = view.service;
    status.value = view.status;
    try {
      storageMode.value = await invoke<"secret_service" | "file">("storage_mode");
      trayAvailable.value = await invoke<boolean>("tray_available");
    } catch {
      // Older helper without runtime metadata.
    }
    if (session.value) await refresh();
  } catch (err) {
    error.value = messageOf(err).message;
  } finally {
    booting.value = false;
  }
}

async function login() {
  if (signingIn.value) return;
  signingIn.value = true;
  error.value = "";
  trustMismatch.value = false;
  try {
    session.value = await invoke<Session>("login");
    backend.value = session.value.backend;
    backendDraft.value = session.value.backend;
    await refresh();
  } catch (err) {
    error.value = messageOf(err).message;
  } finally {
    signingIn.value = false;
  }
}

async function refresh() {
  if (!session.value || busy.value) return;
  try {
    const next = await invoke<Status>("status");
    applyStatus(next);
    error.value = "";
  } catch (err) {
    const parsed = messageOf(err);
    if (parsed.code === "unauthorized") {
      session.value = undefined;
      status.value = undefined;
      error.value = "登录已过期，请重新登录";
    } else if (parsed.code !== "service_unavailable") {
      error.value = parsed.message;
    }
  }
}

async function connect() {
  if (!session.value || busy.value) return;
  busy.value = true;
  error.value = "";
  trustMismatch.value = false;
  try {
    applyStatus(await invoke<Status>("connect"));
  } catch (err) {
    const parsed = messageOf(err);
    trustMismatch.value = parsed.code === "profile_trust_mismatch";
    error.value = parsed.message;
    await refresh();
  } finally {
    busy.value = false;
  }
}

async function disconnect() {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    service.value = await invoke<Service>("disconnect");
    await refresh();
  } catch (err) {
    error.value = messageOf(err).message;
  } finally {
    busy.value = false;
  }
}

async function trustBackend() {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    service.value = await invoke<Service>("trust_backend");
    trustMismatch.value = false;
    busy.value = false;
    await connect();
  } catch (err) {
    error.value = messageOf(err).message;
  } finally {
    busy.value = false;
  }
}

async function saveBackend() {
  const value = backendDraft.value.trim();
  if (!value || value === backend.value) {
    settingsOpen.value = false;
    return;
  }
  if (!window.confirm("切换后端会退出当前登录并停止隧道。确认切换？")) return;
  try {
    const next = await invoke<string>("save_backend", { backend: value });
    backend.value = next;
    backendDraft.value = next;
    session.value = undefined;
    status.value = undefined;
    settingsOpen.value = false;
    error.value = "后端已切换，请重新登录";
  } catch (err) {
    error.value = messageOf(err).message;
  }
}

async function logout() {
  if (!window.confirm("退出登录并停止隧道？")) return;
  try {
    await invoke("logout");
  } finally {
    session.value = undefined;
    status.value = undefined;
    settingsOpen.value = false;
    error.value = "已退出登录";
  }
}

async function openLogs() {
  try {
    await invoke("open_logs");
  } catch (err) {
    error.value = messageOf(err).message;
  }
}

async function copyDiagnostics() {
  try {
    await navigator.clipboard.writeText(diagnosticSummary.value);
    copyState.value = "已复制";
  } catch {
    copyState.value = "复制失败，请手动选择文本";
  }
}

async function checkUpdates(force = false) {
  if (updateChecking.value) return;
  updateChecking.value = true;
  try {
    const view = await invoke<UpdateView | null>("check_update", { force });
    updateInfo.value = view ?? undefined;
    updateError.value = "";
  } catch (err) {
    if (force) updateError.value = messageOf(err).message;
  } finally {
    updateChecking.value = false;
  }
}

async function skipUpdate() {
  if (!updateInfo.value) return;
  try {
    await invoke("skip_update", { version: updateInfo.value.latest_version });
    updateInfo.value = undefined;
    updateError.value = "";
  } catch (err) {
    updateError.value = messageOf(err).message;
  }
}

async function downloadUpdate() {
  if (!updateInfo.value || updateDownloading.value) return;
  updateDownloading.value = true;
  updateError.value = "";
  try {
    const path = await invoke<string>("download_update");
    updateInfo.value = undefined;
    await invoke("install_update", { path });
    await checkInstalledUpdate();
  } catch (err) {
    updateError.value = messageOf(err).message;
  } finally {
    updateDownloading.value = false;
  }
}

async function loadAppVersion() {
  try {
    appVersion.value = await invoke<string>("app_version");
  } catch {
    appVersion.value = "";
  }
}

async function checkInstalledUpdate() {
  try {
    pendingVersion.value = (await invoke<string | null>("installed_update_version")) ?? "";
  } catch {
    pendingVersion.value = "";
  }
}

function restartApp() {
  void invoke("restart_app");
}

function startPolling() {
  window.clearInterval(pollTimer);
  pollTimer = window.setInterval(() => {
    if (session.value && !settingsOpen.value && !booting.value) void refresh();
  }, 10_000);
}

onMounted(async () => {
  await bootstrap();
  await loadAppVersion();
  void checkUpdates(false);
  await checkInstalledUpdate();
  updateTimer = window.setInterval(() => void checkInstalledUpdate(), 30_000);
  startPolling();
  try {
    unlistenTray = await listen<string>("tray-action", (event) => {
      if (event.payload === "connect") void connect();
      else if (event.payload === "disconnect") void disconnect();
      else if (event.payload === "refresh") void refresh();
    });
  } catch {
    // Tray events are unavailable in browser-only preview.
  }
});

onBeforeUnmount(() => {
  window.clearInterval(pollTimer);
  window.clearInterval(updateTimer);
  unlistenTray?.();
  unlistenFocus?.();
});
</script>

<template>
  <main class="app">
    <section v-if="booting" class="splash">
      <img src="/baiwu-mark.svg" alt="" class="logo-lg" />
      <strong>百务</strong>
      <span>正在恢复会话…</span>
    </section>

    <section v-else-if="!session" class="login">
      <div class="login-card">
        <div class="brand-row">
          <img src="/baiwu-mark.svg" alt="百务" class="logo" />
          <div>
            <h1>百务</h1>
            <p>企业网络与业务工作台</p>
          </div>
        </div>
        <div class="login-copy">
          <h2>使用公司账号登录</h2>
          <p>登录后自动登记 Linux 设备，并接入管理员分配的企业网络。</p>
        </div>
        <button class="primary wide" :disabled="signingIn" @click="login">
          {{ signingIn ? "正在打开浏览器…" : "登录公司账号" }}
        </button>
        <div v-if="error" class="notice error">{{ error }}</div>
        <p class="backend-line">后端：<code>{{ displayBackend || "未配置" }}</code></p>
        <p class="fine">OIDC 使用系统默认浏览器完成授权，回调仅在本机 127.0.0.1 上监听。</p>
      </div>
    </section>

    <template v-else>
      <aside class="sidebar">
        <div class="brand-row">
          <img src="/baiwu-mark.svg" alt="百务" class="logo" />
          <div>
            <strong>百务</strong>
            <span>Linux 客户端</span>
          </div>
        </div>
        <nav>
          <button class="nav-item active"><span class="nav-dot"></span>连接工作台</button>
          <button class="nav-item" :class="{ active: settingsOpen }" @click="settingsOpen = true">
            <span class="nav-dot"></span>设置
          </button>
        </nav>
        <div class="sidebar-foot">
          <span>{{ session.username }}</span>
          <small>{{ displayBackend }}</small>
        </div>
      </aside>

      <section class="content">
        <header class="topbar">
          <div class="status-pill" :class="{ ok: connected, waiting: connecting }">
            <i></i>{{ statusText() }}
          </div>
          <button class="icon-button" title="刷新" @click="refresh">↻</button>
        </header>

        <div v-if="error" class="notice error">{{ error }}</div>
        <div v-if="trustMismatch" class="notice warning">
          当前后端的 profile 公钥与系统服务已 pin 的公钥不一致。
          <button class="link-button" @click="trustBackend">信任新后端并重连</button>
        </div>
        <div v-if="storageMode === 'file'" class="notice warning">
          未检测到 Secret Service，设备密钥与会话已回退到 0600 文件存储。建议启用 GNOME Keyring 或 KWallet。
        </div>
        <div v-if="updateInfo" class="notice info">
          发现新版本 v{{ updateInfo.latest_version }}（当前 {{ appVersion || updateInfo.current_version }}）。
          <button class="link-button" :disabled="updateDownloading" @click="downloadUpdate">
            {{ updateDownloading ? "下载中…" : "下载并安装" }}
          </button>
          <button class="link-button" @click="skipUpdate">稍后</button>
        </div>
        <div v-if="pendingVersion" class="notice info">
          已更新到 v{{ pendingVersion }}，重启后生效。
          <button class="link-button" @click="restartApp">重启应用</button>
        </div>
        <div v-if="updateError" class="notice error">更新：{{ updateError }}</div>

        <template v-if="!settingsOpen">
          <div class="hero-card">
            <div class="hero-copy">
              <span class="eyebrow">企业网络</span>
              <h1>{{ connected ? "已接入公司网络" : connecting ? "正在建立隧道" : "尚未接入公司网络" }}</h1>
              <p>{{ connected ? "当前设备已获得企业虚拟 IP，可以通过 Split Tunnel 访问授权资源。" : "使用当前设备身份获取短期凭据并连接默认企业网络。" }}</p>
              <div class="actions">
                <button v-if="!connected" class="primary" :disabled="busy || connecting" @click="connect">
                  {{ busy || connecting ? "正在连接…" : "连接公司网络" }}
                </button>
                <button v-else class="danger" :disabled="busy" @click="disconnect">断开公司网络</button>
                <button class="quiet" :disabled="busy" @click="settingsOpen = true">设置</button>
              </div>
            </div>
            <div class="signal" :class="{ live: connected }">
              <div class="signal-ring"></div>
              <div class="signal-core"></div>
              <span>{{ connected ? "READY" : "WAITING" }}</span>
            </div>
          </div>

          <div class="grid">
            <article class="metric">
              <span>虚拟 IP</span>
              <strong>{{ status?.ipv4?.split("/")[0] || "—" }}</strong>
              <small>{{ status?.ipv4 ? "由控制面分配" : "连接后显示" }}</small>
            </article>
            <article class="metric">
              <span>设备</span>
              <strong>{{ status?.deviceId || "—" }}</strong>
              <small>平台 Linux · P-256</small>
            </article>
            <article class="metric">
              <span>凭据到期</span>
              <strong>{{ formatTime(status?.credentialExpiresAt) }}</strong>
              <small>重新连接时自动续签</small>
            </article>
            <article class="metric">
              <span>最近在线</span>
              <strong>{{ formatTime(status?.lastSeenAt) }}</strong>
              <small>{{ service.running ? `系统服务 ${service.version ?? ""}` : "系统服务未运行" }}</small>
            </article>
          </div>

          <div class="panel">
            <div class="panel-head">
              <div>
                <span class="eyebrow">系统服务</span>
                <h2>{{ service.running ? "本地服务运行中" : "本地服务未运行" }}</h2>
              </div>
              <span class="health" :class="{ ok: service.running && service.ready }">{{ service.ready ? "就绪" : service.running ? "同步中" : "不可用" }}</span>
            </div>
            <p class="muted">
              {{ service.running ? "系统服务负责 profile 验签、TUN 和 EasyTier core 进程。" : "请确认 deb 已安装且 baiwu-helper 服务已启动。" }}
            </p>
          </div>
        </template>

        <template v-else>
          <div class="page-title">
            <span class="eyebrow">Settings</span>
            <h1>设置</h1>
            <p>后端地址、系统服务诊断和账号。</p>
          </div>

          <section class="panel">
            <span class="eyebrow">控制面</span>
            <h2>当前后端</h2>
            <p class="muted">默认后端由安装包提供；切换会清除当前会话并停止隧道。</p>
            <div class="field">
              <input v-model="backendDraft" spellcheck="false" placeholder="https://baiwu.gataccay.com" />
              <button class="primary" @click="saveBackend">切换</button>
            </div>
            <p class="fine">OIDC 与 profile 公钥都从当前后端获取；系统服务按后端 origin pin。</p>
          </section>

          <section class="panel">
            <span class="eyebrow">运行时</span>
            <h2>系统服务与日志</h2>
            <div class="settings-row"><span>系统服务版本</span><strong>{{ service.version || "未连接" }}</strong></div>
            <div class="settings-row"><span>系统服务状态</span><strong>{{ service.running ? (service.ready ? "就绪" : "同步中") : "未运行" }}</strong></div>
            <div class="settings-row"><span>凭据存储</span><strong>{{ storageMode === "file" ? "0600 文件（降级）" : "Secret Service" }}</strong></div>
            <div class="settings-row"><span>托盘</span><strong>{{ trayAvailable ? "可用" : "不可用" }}</strong></div>
            <div class="settings-row"><span>设备 ID</span><code>{{ status?.deviceId || "—" }}</code></div>
            <div class="actions">
              <button class="quiet" @click="openLogs">打开日志位置</button>
              <button class="quiet" @click="refresh">刷新状态</button>
            </div>
          </section>

          <section class="panel">
            <span class="eyebrow">诊断</span>
            <h2>可复制的诊断摘要</h2>
            <pre class="diagnostics">{{ diagnosticSummary }}</pre>
            <div class="actions">
              <button class="quiet" @click="copyDiagnostics">复制摘要</button>
              <span class="fine">{{ copyState }}</span>
            </div>
          </section>

          <section class="panel">
            <span class="eyebrow">更新</span>
            <h2>应用更新</h2>
            <div class="settings-row"><span>当前版本</span><strong>{{ appVersion || "—" }}</strong></div>
            <div v-if="updateInfo" class="settings-row"><span>最新版本</span><strong>v{{ updateInfo.latest_version }}</strong></div>
            <div v-if="pendingVersion" class="settings-row"><span>已安装</span><strong>v{{ pendingVersion }}</strong></div>
            <p v-if="updateInfo?.notes" class="muted">{{ updateInfo.notes }}</p>
            <div v-if="updateError" class="notice error">{{ updateError }}</div>
            <div class="actions">
              <button class="quiet" :disabled="updateChecking" @click="checkUpdates(true)">
                {{ updateChecking ? "检查中…" : "检查更新" }}
              </button>
              <button v-if="updateInfo" class="primary" :disabled="updateDownloading" @click="downloadUpdate">
                {{ updateDownloading ? "下载中…" : "下载并安装" }}
              </button>
              <button v-if="updateInfo" class="quiet" @click="skipUpdate">稍后</button>
              <button v-if="pendingVersion" class="primary" @click="restartApp">重启应用</button>
            </div>
          </section>

          <section class="panel">
            <span class="eyebrow">账号</span>
            <h2>{{ session.username }}</h2>
            <p class="muted">{{ session.email || "公司 OIDC 账号" }}</p>
            <div class="actions">
              <button class="danger" @click="logout">退出登录并断开</button>
            </div>
          </section>
        </template>
      </section>
    </template>
  </main>
</template>
