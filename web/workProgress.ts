import type { DownloadProgress, Job, sectionNames } from "./api";

type Analysis = keyof typeof sectionNames;
export type Kind = "source" | "asr" | "live" | Analysis;
type State = Job["state"] | "blocked";
export type Step = {
  kind: Kind;
  state: State;
  ready?: number;
  total?: number;
};

// A legacy job can own both the transcript and its analysis. New analyses
// reference a transcript version and never count as another transcription.
export function steps(j: Job): Step[] {
  const result: Step[] = [];
  const s = j.stats;
  const published = !!j.asset || j.state === "done";
  if (j.mode === "live") return [{ kind: "live", state: j.state }];
  if (j.mode !== "rejudge") {
    const speech =
      !!j.download ||
      j.mode === "audio" ||
      j.mode === "retranscribe" ||
      s?.source === "oMLX 語音";
    const acquired =
      !j.download && (published || !!s?.source || j.mode === "retranscribe");
    result.push({
      kind: "source",
      state: acquired ? "done" : j.state,
      ...(j.download && { ready: j.download.bytes, total: j.download.total }),
    });
    if (speech)
      result.push({
        kind: "asr",
        state: published ? "done" : acquired ? j.state : "blocked",
        ready: s?.ready,
        total: s?.total,
      });
  }
  if (j.models?.only) return result;
  const p = j.models?.profile;
  function analysis(
    kind: Analysis,
    enabled: boolean,
    ready?: number,
    total?: number,
  ) {
    if (!enabled) return;
    const part = j.sections?.[kind];
    // Preserve finished passes when a sibling fails or the job is paused.
    let state: State = j.state;
    if (part?.state === "done" || part?.state === "failed") state = part.state;
    else if (!published && j.mode !== "rejudge") state = "waiting";
    else if (j.state === "running" && part) state = part.state;
    result.push({
      kind,
      state,
      ready: part?.ready ?? ready,
      total: part?.total ?? total,
    });
  }
  analysis("commands", p?.commands ?? true, s?.reviewed, s?.candidates);
  analysis(
    "highlight",
    p?.highlights ?? !!j.models?.discover,
    s?.scanned,
    s?.scanTotal,
  );
  analysis(
    "chapter",
    p?.chapters ?? !!j.models?.discover,
    s?.scanned,
    s?.scanTotal,
  );
  return result;
}

export function percent(step: Step) {
  if (step.state === "done") return 100;
  if (!step.total) return undefined;
  return Math.min(99, Math.floor((100 * (step.ready ?? 0)) / step.total));
}

function byteSize(bytes: number) {
  if (bytes < 1024) return Math.round(bytes) + " B";
  const unit = bytes >= 2 ** 30 ? 3 : bytes >= 2 ** 20 ? 2 : 1;
  return (bytes / 1024 ** unit).toFixed(1) + ["", " KiB", " MiB", " GiB"][unit];
}

export function downloadInfo(d: DownloadProgress) {
  const pct = percent({
    kind: "source",
    state: "running",
    ready: d.bytes,
    total: d.total,
  });
  const approx = d.estimated ? "約 " : "";
  const idle = d.idleSeconds;
  const elapsed =
    idle < 60
      ? idle + " 秒"
      : Math.floor(idle / 60) + " 分 " + (idle % 60) + " 秒";
  const stalled = idle >= 30;
  return {
    percent: pct,
    percentText: pct == null ? "" : approx + pct + "%",
    amount: d.total
      ? byteSize(d.bytes) + " / " + approx + byteSize(d.total)
      : d.bytes
        ? "已下載 " + byteSize(d.bytes)
        : "等待下載資料",
    speed:
      idle < 10 && d.bytesPerSecond ? byteSize(d.bytesPerSecond) + "/s" : "",
    stalled,
    activity: stalled
      ? "已 " + elapsed + " 未收到新資料"
      : !d.bytes
        ? "正在連線 · " + elapsed
        : idle < 2
          ? "剛剛更新"
          : elapsed + "前更新",
  };
}

export function summarize(items: Step[]) {
  const count = (state: State) => items.filter((x) => x.state === state).length;
  const done = count("done"),
    failed = count("failed"),
    paused = count("cancelled");
  const active = items.filter((x) => x.state === "running");
  const waiting = items.length - done - failed - paused - active.length;
  const progress = active.length === 1 ? percent(active[0]) : undefined;
  return {
    done,
    total: items.length,
    active: active.length,
    progress,
    failed,
    paused,
    waiting,
  };
}
