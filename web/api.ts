import { downloadInfo } from "./workProgress";

export type Config = {
  configured: boolean;
  audioEvents: boolean;
  retainAudio: number;
  asr: string;
  llm: string;
};
export const labels = {
  waiting: "等待逐字稿",
  queued: "排隊中",
  running: "分析中",
  done: "已完成",
  failed: "失敗",
  cancelled: "已暫停",
};
export const types = {
  highlight: "精彩時刻",
  chapter: "章節時間軸",
  all: "全部",
  clip: "Shorts",
  mark: "時間軸",
  both: "Shorts ＋ 時間軸",
  rule: "規則擷取",
  review: "待確認",
};
export type Pane = "commands" | "highlight" | "chapter" | "text";
export type Rule = {
  name: string;
  prompt: string;
  enabled: boolean;
  color: string;
  keywords: string;
  before: number;
  after: number;
};
export type Profile = {
  builtin?: boolean;
  rules?: Rule[] | null;
  sharedPrompt?: string;
  chapterPrompt?: string;
  id: number;
  etag?: string;
  name: string;
  default: boolean;
  commands: boolean;
  full: boolean;
  prompt: string;
  categories: string;
  keywords: string;
  before: number;
  after: number;
  highlights: boolean;
  preference: string;
  threshold: string;
  chapters: boolean;
  detail: string;
};
export type Version = {
  id: number;
  asset: number;
  producer: number;
  source: string;
  duration: number;
  lines: number;
  created?: string;
};
export type Video = {
  id: number;
  vid: string;
  kind: string;
  title: string;
  versions: Version[];
};
export type Section = {
  state: "queued" | "running" | "done" | "failed" | "waiting";
  ready: number;
  total: number;
  error?: string;
};
export const sectionNames = {
  commands: "規則擷取",
  highlight: "精彩時刻",
  chapter: "章節時間軸",
};
export type Analyze = (version: number, from?: Job) => void;
export const libraryPath = (version: number) => "#transcripts/" + version;
export const requestID = () =>
  crypto.randomUUID?.() ??
  Array.from(crypto.getRandomValues(new Uint32Array(4))).join("-");
export type Asset = {
  version: number;
  video: number;
  id: number;
  title: string;
  vid: string;
  lines: number;
  duration: number;
  source: string;
};
export type AudioFile = {
  id: number;
  vid: string;
  title: string;
  bytes: number;
  duration: number;
  pinned: boolean;
};
type Retry = {
  step: string;
  count: number;
  limit: number;
  reason: string;
  next: number;
  recovered: boolean;
};
export type DownloadProgress = {
  bytes: number;
  total?: number;
  estimated?: boolean;
  bytesPerSecond?: number;
  idleSeconds: number;
};
export type Job = {
  download?: DownloadProgress;
  final?: boolean;
  video: number;
  version: number;
  cleared?: boolean;
  sections?: Record<string, Section>;
  markerCounts?: Record<keyof typeof sectionNames, number>;
  cacheWarning?: string;
  stats?: Partial<Timeline>;
  transcribeRetry?: Retry;
  judgeRetry?: Retry;
  waitingSince?: number;
  finishing?: boolean;
  mode: string;
  asset: number;
  models?: {
    liveMinutes?: number;
    profile?: Profile;
    engine?: number;
    vad?: boolean;
    editedFrom?: number;
    chatModel?: string;
    asr: string;
    llm: string;
    ai: boolean;
    only?: boolean;
    recording?: number;
    keepAudio?: boolean;
    discover?: boolean;
    before?: number;
    after?: number;
  };
  revision: number;
  id: number;
  title: string;
  vid: string;
  state: keyof typeof labels;
  stage: string;
  count: number;
  progress: number;
};
export const resultJob = (job: Job) =>
  job.state === "done" && !job.models?.only;
export const jobPath = (j: Job) =>
  j.state !== "done"
    ? "#dashboard/" + j.id
    : j.models?.only
      ? libraryPath(j.version)
      : "#events/" + j.id;
export function partialSummary(job: Job) {
  const n = job.markerCounts;
  if (!n) return "";
  return [
    n.chapter && n.chapter + " 章",
    n.highlight && n.highlight + " 個精彩時刻",
    n.commands && n.commands + " 筆規則擷取",
  ]
    .filter(Boolean)
    .join(" · ");
}

export function populatedPane(
  markers: Marker[],
  live: boolean,
): Exclude<Pane, "text"> | undefined {
  const available = new Set(
    markers
      .filter((m) => !m.pending)
      .map((m) =>
        m.type === "chapter" || m.type === "highlight" ? m.type : "commands",
      ),
  );
  const order = live
    ? (["chapter", "highlight", "commands"] as const)
    : (["commands", "chapter", "highlight"] as const);
  return order.find((key) => available.has(key));
}

export const modelName = (j: Job) =>
  (j.final ? "定稿 · " : "") + versionLabel(j);
const versionLabel = (j: Job) =>
  j.models?.editedFrom
    ? j.models.chatModel === "批次修正"
      ? "批次修正自 A" + j.models.editedFrom
      : "對話修訂 A" + j.models.editedFrom + " · " + j.models.chatModel
    : j.mode === "live"
      ? "直播追錄 · " + j.models?.asr
      : j.models?.only
        ? "僅轉錄"
        : j.models?.llm
          ? j.models.llm +
            (j.models.profile
              ? " · " + j.models.profile.name
              : j.models.discover
                ? " · 全片分析"
                : "")
          : j.models
            ? "關鍵字比對"
            : j.stage;
export type Marker = {
  tags?: string[];
  reason?: string;
  category?: string;
  title?: string;
  pending?: boolean;
  summary?: string;
  excerpt?: { start: number; end: number };
  type: Exclude<keyof typeof types, "all">;
  at: number;
  text: string;
  precise: boolean;
};
export type Timeline = {
  liveThrough?: number;
  liveChunks?: number;
  liveGaps?: { start: number; end: number }[];
  lastAudio?: number;
  audioSeconds?: number;
  workSeconds?: number;
  source?: string;
  duration?: number;
  total?: number;
  ready?: number;
  lines?: number;
  ai?: boolean;
  reviewed?: number;
  scanned?: number;
  scanTotal?: number;
  candidates?: number;
  markers: Marker[];
};
export type Phrase = {
  suspect?: boolean;
  at: number;
  end?: number;
  text: string;
};
export const clock = (at: number) =>
  time({ at, text: "", type: "review", precise: true });
export async function api<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch("/api/" + path, {
    headers: {
      Accept: "application/json",
      "X-Vodex": "1",
      ...(body === undefined ? {} : { "Content-Type": "application/json" }),
    },
    ...(body === undefined
      ? {}
      : { method: "POST", body: JSON.stringify(body) }),
  });
  if (res.status === 401 && path !== "login") {
    location.replace("/login" + location.hash);
    throw new Error("登入已失效，請重新登入。");
  }
  const data = await res.json();
  if (!res.ok) throw new Error(data.detail || "操作失敗");
  return data;
}
export const time = (m: Marker) =>
  (m.precise ? "" : "約 ") +
  [Math.floor(m.at / 3600), Math.floor(m.at / 60) % 60, Math.floor(m.at) % 60]
    .map((n) => String(n).padStart(2, "0"))
    .join(":");
export const link = (vid: string, t: number) =>
  vid ? "https://youtu.be/" + vid + "?t=" + Math.max(0, Math.floor(t)) : "";
export function csv(id: number, rows: string[][]) {
  const data = [
    [
      "定位時間",
      "類別",
      "逐字稿",
      "連結",
      "情境摘要",
      "建議起點",
      "建議終點",
      "事件連結",
      "標題",
      "自訂類別",
      "收錄原因",
    ],
    ...rows,
  ]
    .map((row) =>
      row
        .map(
          (s) =>
            '"' +
            (/^\s*[=+@-]/.test(s) ? "'" : "") +
            s.replaceAll('"', '""') +
            '"',
        )
        .join(","),
    )
    .join("\r\n");
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob(["\uFEFF" + data], { type: "text/csv" }),
  );
  a.download = "vodex-" + id + ".csv";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 2000);
}

export const sizeText = (n: number) =>
  n >= 1073741824
    ? (n / 1073741824).toFixed(1) + " GB"
    : Math.ceil(n / 1048576) + " MB";
export const transcribed = (j: Job) =>
  !!j.asset || j.state === "done" || j.mode === "rejudge";
export const judging = (j: Job) => transcribed(j) && !j.models?.only;
export const busyJob = (j: Job) =>
  j.state === "running" || j.state === "queued" || j.state === "waiting";
export function phaseInfo(j: Job, judge: boolean) {
  if (!judge && j.download) {
    const info = downloadInfo(j.download);
    return {
      status: "音訊下載",
      percent: info.percent,
      volume: [info.amount, info.stalled ? info.activity : info.speed]
        .filter(Boolean)
        .join(" · "),
      done: false,
      waiting: false,
      live: false,
      retry: undefined,
    };
  }
  const s = j.stats;
  const done = judge ? j.state === "done" : transcribed(j);
  const waiting = judge && (!transcribed(j) || j.state === "waiting");
  const streaming = judge && !!j.models?.liveMinutes && !j.asset;
  const live = (j.mode === "live" || streaming) && !done;
  const total = judge
    ? (s?.candidates || 0) + (s?.scanTotal || 0)
    : s?.total || 0;
  const count = judge ? (s?.reviewed || 0) + (s?.scanned || 0) : s?.ready || 0;
  const percent = done
    ? 100
    : waiting || live || !total
      ? 0
      : Math.floor((100 * count) / total);
  const status = done
    ? "已完成"
    : waiting
      ? streaming
        ? "等待後文"
        : busyJob(j)
          ? "等待逐字稿"
          : "轉錄未完成"
      : j.state === "running"
        ? judge
          ? "判讀中"
          : live
            ? "追錄中"
            : "轉錄中"
        : labels[j.state];
  const volume = streaming
    ? "已分析至 " + clock(s?.liveThrough ?? 0)
    : judge && done
      ? j.count + " 個事件"
      : waiting
        ? ""
        : live || (!judge && done)
          ? (s?.lines || 0).toLocaleString() + " 句"
          : total
            ? count + " / " + total + (judge ? " 項" : " 段")
            : "";
  return {
    status,
    percent,
    volume: judge
      ? [partialSummary(j), volume].filter(Boolean).join(" · ")
      : volume,
    done,
    waiting,
    live,
    retry: judge ? j.judgeRetry : j.transcribeRetry,
  };
}

export const laneFor = (j: Job) =>
  j.mode === "rejudge"
    ? j.models?.liveMinutes
      ? "liveAnalysis"
      : "analysis"
    : j.mode === "live"
      ? "live"
      : "source";
