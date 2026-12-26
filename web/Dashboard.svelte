<script lang="ts">
  import type { Snippet } from "svelte";
  import DownloadMeter from "./DownloadMeter.svelte";
  import Workspace from "./Workspace.svelte";
  import {
    clock,
    jobPath,
    laneFor,
    labels,
    libraryPath,
    modelName,
    sectionNames,
    type Job,
  } from "./api";
  import {
    steps,
    percent,
    summarize,
    type Kind,
    type Step,
  } from "./workProgress";
  let {
    jobs,
    loaded,
    id,
    filter,
    change,
    toast,
    children,
  }: {
    jobs: Job[];
    loaded: boolean;
    id: number;
    filter?: string;
    change: (job: Job, action: string) => Promise<void>;
    toast: (message: string) => void;
    children: Snippet;
  } = $props();

  const names = {
    source: "音訊／字幕",
    asr: "語音轉錄",
    live: "直播追錄",
    ...sectionNames,
  };
  const kinds = Object.keys(names) as Kind[];
  const status = { ...labels, running: "執行中", blocked: "等待音訊" };
  const order = {
    running: 0,
    queued: 1,
    waiting: 2,
    failed: 3,
    cancelled: 4,
    done: 5,
  };
  let selected = $derived(kinds.find((k) => k === filter));
  let rows = $derived(
    jobs
      .filter((j) => !j.cleared)
      .map((j) => ({
        j,
        parts: steps(j),
        retry: j.judgeRetry?.next ? j.judgeRetry : j.transcribeRetry,
      })),
  );
  let summary = $derived.by(() => {
    const parts = rows.flatMap((r) => r.parts);
    return kinds.map((kind) => ({
      kind,
      ...summarize(parts.filter((x) => x.kind === kind)),
    }));
  });
  let liveJob = $derived(
    jobs.find((j) => j.mode === "live" && j.state === "running"),
  );
  let visible = $derived(
    rows.filter((r) => !selected || r.parts.some((p) => p.kind === selected)),
  );
  let queue = $derived(
    visible
      .filter((r) => r.j.state !== "done")
      .sort(
        (a, b) =>
          order[a.j.state] - order[b.j.state] ||
          (a.j.state === "queued" ? a.j.id - b.j.id : 0),
      ),
  );
  let waiting = $derived(
    jobs
      .filter(
        (j) =>
          j.state === "queued" && current && laneFor(j) === laneFor(current),
      )
      .reverse(),
  );
  let current = $derived(queue.find((r) => r.j.id === id)?.j);
  let recent = $derived(visible.filter((r) => r.j.state === "done"));
  let limit = $state(6);

  function detail(j: Job, step: Step) {
    if (step.kind === "live") {
      const text =
        j.state !== "running"
          ? labels[j.state]
          : j.finishing
            ? "保存中"
            : j.waitingSince
              ? "等待復播"
              : "追錄中";
      return (
        text +
        " · " +
        clock(j.stats?.duration ?? 0) +
        " · " +
        (j.stats?.lines ?? 0) +
        " 句"
      );
    }
    if (j.models?.liveMinutes && !j.asset && step.state === "waiting")
      return "等待後文 · 已分析至 " + clock(j.stats?.liveThrough ?? 0);
    if (step.kind === "source" && step.state === "done")
      return j.stats?.source || "已取得";
    if (step.kind === "source" && step.state === "running") return j.stage;
    const pct = percent(step);
    return (
      status[step.state] +
      (step.total && pct != null && step.state !== "done"
        ? " " + pct + "% · " + (step.ready ?? 0) + "/" + step.total
        : "")
    );
  }
  function target(j: Job) {
    if (
      selected &&
      selected in sectionNames &&
      (j.state === "done" || j.count > 0)
    )
      return "#events/" + j.id + "/" + selected;
    if (j.state === "done" && selected) {
      if (j.version) return libraryPath(j.version);
    }
    return jobPath(j);
  }
</script>

{#if loaded}
  <section aria-label="各類工作進度">
    <div class="legend">
      <small>已完成 / 總數 · 點選類別篩選任務</small>
      {#if selected || current}<a href="#dashboard">顯示全部</a>{/if}
    </div>
    <div class="board">
      {#each summary as card (card.kind)}
        <a
          class="panel card"
          href={selected === card.kind
            ? "#dashboard"
            : "#dashboard/" + card.kind}
          aria-current={selected === card.kind ? "true" : undefined}
        >
          <b>{names[card.kind]}</b>
          <div class="amount">
            {card.total ? card.done : "—"}{#if card.total}<small>
                / {card.total}
              </small>{/if}
          </div>
          <div class="track" aria-hidden="true">
            {#if card.total}
              <i
                data-state="done"
                style:width={(100 * card.done) / card.total + "%"}
              ></i>
              {#if card.progress}
                <i
                  data-state="running"
                  style:width={card.progress / card.total + "%"}
                ></i>
              {/if}
            {/if}
          </div>
          <div class="caption">
            {#if card.active}<span data-state="running">
                {#if card.kind === "live" && liveJob}
                  {liveJob.finishing
                    ? "保存中"
                    : liveJob.waitingSince
                      ? "等待復播"
                      : "追錄中"}
                  {clock(liveJob.stats?.duration ?? 0)}
                {:else}
                  執行中 {card.progress != null
                    ? card.progress + "%"
                    : card.active}
                {/if}
              </span>{/if}
            {#if card.failed}<span data-state="failed">
                失敗 {card.failed}
              </span>{/if}
            {#if card.waiting}<span>等待 {card.waiting}</span>{/if}
            {#if card.paused}<span data-state="cancelled">
                暫停 {card.paused}
              </span>{/if}
            {#if !card.total}尚無工作{:else if card.done === card.total}<span
                data-state="done"
              >
                全部完成
              </span>{/if}
          </div>
        </a>
      {/each}
    </div>
  </section>
{/if}

<div hidden={!!current || !!selected}>{@render children()}</div>

{#if current}
  {#key current.id}
    <Workspace
      {jobs}
      {current}
      position={waiting.indexOf(current) + 1}
      {change}
      {toast}
    />
  {/key}
{/if}

{#snippet task({ j, parts, retry }: (typeof rows)[number])}
  <a
    class="task"
    href={target(j)}
    aria-current={current?.id === j.id ? "true" : undefined}
  >
    <div class="info">
      <b>{j.title}</b>
      <small>
        #{j.id}{j.version ? " · T" + j.version : ""}{!j.models?.only
          ? " · A" + j.id
          : ""} · {j.models?.only && j.mode !== "live"
          ? j.stats?.source && j.stats.source !== "oMLX 語音"
            ? j.stats.source
            : j.models.asr || "字幕"
          : modelName(j)}
      </small>
    </div>
    {#if j.state === "done"}
      <div class="finished">
        {#each parts as part}<span>{names[part.kind]}</span>{/each}
      </div>
      <small>
        {j.models?.only
          ? (j.stats?.lines ?? 0).toLocaleString() + " 句"
          : j.count + " 個事件"}
      </small>
    {:else}
      <div class="parts">
        {#each parts as part}
          <div
            data-state={part.state}
            class={{ downloading: part.kind === "source" && !!j.download }}
          >
            {#if part.kind === "source" && j.download}
              <DownloadMeter download={j.download} />
            {:else}
              <b>
                {names[
                  part.kind
                ]}{#if j.markerCounts && (part.kind === "chapter" || part.kind === "highlight" || part.kind === "commands")}
                  · {j.markerCounts[part.kind]}{/if}
              </b>
              <div class="track">
                <i style:width={(percent(part) ?? 0) + "%"}></i>
              </div>
              <span>{detail(j, part)}</span>
            {/if}
          </div>
        {/each}
      </div>
      <div class="state" data-state={j.state}>
        {j.models?.liveMinutes && j.state === "waiting"
          ? "等待後文"
          : status[j.state]}
        {#if j.state === "queued" && j.mode !== "live"}<small>
            第 {waiting.indexOf(j) + 1} 位
          </small>{/if}
        {#if retry?.next && j.state === "running"}<small>
            重試 {retry.count}/{retry.limit}
          </small>{/if}
      </div>
    {/if}
    <span class="arrow">›</span>
  </a>
{/snippet}

{#if loaded}
  {#if queue.length}
    <section class="panel list-panel">
      <div class="heading">
        <h2>{selected ? names[selected] + " · " : ""}任務佇列</h2>
        <small>{queue.length} 筆</small>
      </div>
      {#each queue as row (row.j.id)}{@render task(row)}{/each}
    </section>
  {/if}
  {#if recent.length}
    <section class="panel list-panel">
      <div class="heading">
        <h2>{selected ? names[selected] + " · " : ""}最近完成</h2>
        <small>{recent.length} 筆</small>
      </div>
      {#each recent.slice(0, limit) as row (row.j.id)}{@render task(row)}{/each}
      {#if recent.length > limit}<button
          class="link more"
          onclick={() => (limit += 12)}
        >
          顯示更多
        </button>{/if}
    </section>
  {:else if !queue.length}
    <div class="panel list-panel empty">
      {#if selected}<h3>尚無「{names[selected]}」任務</h3>
        <a class="action" href="#dashboard">返回總覽新增任務</a>
      {:else}<h3>貼入影片連結或匯入字幕，開始新任務</h3>
        <p>
          系統會保存完整逐字稿，並依設定檔擷取符合規則的事件、精彩時刻和章節。
        </p>{/if}
    </div>
  {/if}
{/if}

<style>
  .legend,
  .caption,
  .finished {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 4px 9px;
  }
  .legend {
    justify-content: space-between;
    margin: 0 0 9px;
    font-size: 13px;
    color: var(--accent);
  }
  .board {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 10px;
    margin-bottom: 18px;
  }
  .card {
    padding: 14px 16px;
    font-size: 14px;
    color: #303851;
    border-radius: 13px;
  }
  .card:hover,
  .task:hover,
  .task[aria-current],
  .card[aria-current] {
    background: #faf9ff;
    border-color: #ae9dff;
  }
  .card[aria-current] {
    box-shadow: inset 0 0 0 1px var(--accent);
  }
  .amount {
    font-size: 25px;
    font-weight: 700;
    line-height: 1.45;
    margin-top: 3px;
    font-variant-numeric: tabular-nums;
  }
  .amount small {
    margin-left: 4px;
    font-size: 15px;
    font-weight: 500;
  }
  [data-state] {
    --ink: var(--muted);
    --bar: #9faac0;
  }
  [data-state="running"] {
    --ink: var(--accent);
    --bar: var(--accent);
  }
  [data-state="failed"] {
    --ink: #b83b25;
    --bar: #de6247;
  }
  [data-state="cancelled"] {
    --ink: #985608;
    --bar: #e5a148;
  }
  [data-state="done"] {
    --ink: #08795c;
    --bar: #19ab83;
  }
  .track {
    display: flex;
    overflow: hidden;
    height: 5px;
    border-radius: 4px;
    background: #eceff6;
    margin: 7px 0;
  }
  .track i {
    display: block;
    background: var(--bar);
    height: 100%;
  }
  .caption,
  .caption span,
  .parts span,
  .state {
    font-size: 12px;
    color: var(--ink, var(--muted));
  }
  .list-panel {
    margin: 18px 0 26px;
  }
  .task {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(0, 3fr) auto 10px;
    align-items: center;
    gap: 18px;
    padding: 15px 22px;
    font-size: 14px;
  }
  .task + .task {
    border-top: 1px solid var(--border);
  }
  .info b,
  .info small {
    display: block;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .info small {
    margin-top: 3px;
  }
  .finished span {
    font-size: 12px;
    background: #f3f4f8;
    color: #53607b;
    border-radius: 6px;
    padding: 2px 7px;
  }
  .parts {
    display: flex;
    flex-wrap: wrap;
    gap: 9px 14px;
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  .parts > div {
    flex: 1 1 130px;
  }
  .parts > .downloading {
    flex: 2 1 220px;
  }
  .state {
    font-size: 14px;
    text-align: right;
    font-weight: 600;
  }
  .state small {
    display: block;
    font-weight: 400;
  }
  .arrow {
    font-size: 22px;
    color: var(--accent);
  }
  .more {
    margin: 10px auto;
  }
  @media (max-width: 1050px) {
    .board {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
    .card {
      padding: 10px 14px;
    }
    .amount {
      display: inline;
      margin-left: 8px;
      font-size: 20px;
    }
  }
  @media (max-width: 800px) {
    .task {
      grid-template-columns: minmax(0, 1fr) auto 9px;
      gap: 8px 12px;
      padding: 14px;
    }
    .finished,
    .parts {
      grid-row: 2;
      grid-column: 1/-1;
    }
    .parts > div {
      flex-basis: 115px;
    }
  }
  @media (max-width: 620px) {
    .board {
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 7px;
    }
    .card {
      padding: 9px 11px;
      font-size: 13px;
    }
    .track {
      display: flex;
      overflow: hidden;
      margin: 5px 0;
    }
    .amount {
      font-size: 17px;
    }
    .amount small {
      font-size: 13px;
    }
    .caption {
      gap: 3px 6px;
    }
  }
</style>
