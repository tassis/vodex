<script lang="ts">
  import { getContext, tick } from "svelte";
  import { libraryPath, type Analyze } from "./api";
  import ChatPanel from "./ChatPanel.svelte";
  import Rules from "./Rules.svelte";
  import { brief } from "./profiles.svelte";
  const analyze = getContext<Analyze>("analyze");
  import Stages from "./Stages.svelte";
  import TimelineView from "./TimelineView.svelte";
  import LiveView from "./LiveView.svelte";
  import Events from "./Events.svelte";
  import GuideExport from "./GuideExport.svelte";
  import {
    api,
    clock,
    csv,
    time,
    link,
    types,
    labels,
    modelName,
    partialSummary,
    populatedPane,
    type Job,
    type Marker,
    type Pane,
    type Timeline,
  } from "./api";
  let {
    current,
    jobs,
    language = [],
    openAnalysis,
    onPane,
    transcript = false,
    versions = [],
    position = 0,
    change,
    toast,
  }: {
    current: Job;
    jobs: Job[];
    language?: string[];
    onPane?: (pane: Pane) => void;
    openAnalysis?: (id: number) => Promise<void>;
    transcript?: boolean;
    versions?: Job[];
    position?: number;
    change: (j: Job, action: string) => Promise<void>;
    toast: (message: string) => void;
  } = $props();
  let streaming = $derived(
    current.mode === "rejudge" &&
      !!current.models?.liveMinutes &&
      !current.asset,
  );
  let peer = $derived(
    current.models?.liveMinutes
      ? jobs.find(
          (j) =>
            j.version === current.version &&
            j.id !== current.id &&
            j.models?.liveMinutes &&
            (j.mode === "live") !== (current.mode === "live"),
        )
      : undefined,
  );
  let live = $derived(current.mode === "live" ? current : peer);
  let analysis = $derived(current.mode === "live" ? peer : current);
  let finishedText = $derived(transcript && !!current.asset);
  let chat = $state(false);
  let assistant = $state<ChatPanel>();
  async function discuss(from?: number, to?: number) {
    chat = true;
    await tick();
    assistant?.setRange(from, to);
  }
  let selected = $state<Marker>();
  let chatReady = $derived(
    openAnalysis &&
      current.state === "done" &&
      current.version &&
      current.asset &&
      !current.models?.only,
  );
  let at = $state<number>();
  let chosen = $state<Pane>();
  let nextAt = $state<number>();
  // Preserve an event's reference time when comparing the same transcript.
  function compare(id: number) {
    const route = ["events", String(id), pane];
    if (at != null) route.push(String(at));
    location.hash = route.join("/");
  }
  function restore() {
    const [route, id, tab, position] = location.hash.slice(1).split("/");
    if (route !== "events" || Number(id) !== current.id) return;
    if (
      tab === "text" ||
      ((tab === "chapter" || tab === "highlight") &&
        view.markers.some((m) => m.type === tab)) ||
      (tab === "commands" && (!profile || profile.commands)) ||
      (tab === "chapter" && (profile?.chapters ?? current.models?.discover)) ||
      (tab === "highlight" && (profile?.highlights ?? current.models?.discover))
    )
      chosen = tab as Pane;
    if (position && Number.isFinite(Number(position)))
      nextAt = Number(position);
  }

  let profile = $derived(current.models?.profile);
  let pane = $derived<Pane>(
    chosen ??
      (current.models?.liveMinutes && profile?.chapters
        ? "chapter"
        : profile && !profile.commands
          ? profile.highlights
            ? "highlight"
            : "chapter"
          : "commands"),
  );
  let view = $state<Timeline>({ markers: [] }),
    err = $state(""),
    ready = $state(false);
  let endpoint = $derived(
    "jobs/" +
      current.id +
      "/timeline?revision=" +
      current.revision +
      "&state=" +
      current.state,
  );
  $effect(() => {
    const url = endpoint;
    let active = true;
    let timer: number | undefined;
    async function refreshTimeline() {
      try {
        const data = await api<Timeline>(url);
        if (!active) return;
        view = { ...data, markers: data.markers ?? [] };
        if (!ready) restore();
        // Only choose a nonempty list until a result or a user selection
        // has been shown. Later batches must not switch the active pane.
        if (!transcript && !current.models?.only && !chosen) {
          chosen = populatedPane(view.markers, !!current.models?.liveMinutes);
        }
        ready = true;
        err = "";
      } catch (e) {
        if (!active) return;
        err = (e as Error).message;
        // A failed refresh must not unmount the open event or its context.
        timer = window.setTimeout(refreshTimeline, 3000);
      }
    }
    void refreshTimeline();
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  });
  let tag = $state("");
  let activeRules = $derived(profile?.rules?.filter((r) => r.enabled) ?? []);
  let filter = $state<keyof typeof types>("all");
  let visible = $derived(
    view.markers.filter((m) =>
      pane === "commands"
        ? m.type !== "highlight" &&
          m.type !== "chapter" &&
          (!tag || m.tags?.includes(tag)) &&
          (filter === "all" ||
            m.type === filter ||
            (m.type === "both" && ["clip", "mark"].includes(filter)))
        : m.type === pane,
    ),
  );

  const filters = ["all", "clip", "mark", "review"] as const;

  async function output(j: Job, copy: boolean) {
    const rows = visible
      .filter((m) => !m.pending)
      .map((m) => [
        time(m),
        types[m.type],
        m.text,
        link(j.vid, m.at),
        m.summary ?? "",
        m.excerpt ? clock(m.excerpt.start) : "",
        m.excerpt ? clock(m.excerpt.end) : "",
        m.excerpt ? link(j.vid, m.excerpt.start) : "",
        m.title ?? "",
        m.category ?? "",
        m.reason ?? "",
      ]);
    if (!rows.length) return toast("沒有可匯出的標記");
    if (copy) {
      try {
        await navigator.clipboard.writeText(
          rows.map((r) => r.join(" ")).join("\n"),
        );
        toast("已複製");
      } catch (e) {
        toast((e as Error).message);
      }
    } else csv(j.id, rows);
  }
</script>

<section class="panel" id="workspace" aria-live="polite">
  <div class="heading">
    <div class="identity">
      {#if current.video}<a class="origin" href={"#videos/" + current.video}>
          影片庫 / T{current.version}
          {#if !current.models?.only}
            · A{current.id}{/if}
        </a>{/if}
      <h2>{current.title}</h2>
      <div class="meta">
        {#if current.final}<strong class="final">定稿</strong>
        {/if}#{current.id} · {finishedText
          ? "轉錄完成"
          : current.state === "done"
            ? current.stage
            : streaming && current.state === "waiting"
              ? "等待後文"
              : labels[
                  current.state
                ]}{#if !transcript && current.models?.ai && current.models.before && !profile?.rules && (!profile || profile.commands)}
          · 前 {current.models.before} 分鐘 / 後 {current.models.after} 分鐘{/if}
      </div>
      {#if transcript && current.mode !== "live"}<small>
          {view.source || "轉錄"}{view.source === "oMLX 語音" || !view.source
            ? " · " + (current.models?.asr || "字幕")
            : ""}{current.models?.vad && view.source === "oMLX 語音"
            ? " · Silero 人聲偵測"
            : ""}
        </small>
      {:else if current.mode === "live"}<small>
          {modelName(current)}{current.models?.vad ? " · Silero 人聲偵測" : ""}
        </small>
      {:else if current.state !== "done" && current.models}<small>
          {current.mode === "rejudge"
            ? streaming
              ? "直播分段分析"
              : "重用逐字稿"
            : current.models.asr || "文字稿"} → {modelName(current)}
        </small>{/if}
    </div>
    <div class="actions">
      {#if ready && !transcript && !current.models?.only && current.mode !== "live"}
        <GuideExport
          job={current}
          markers={view.markers}
          {visible}
          {pane}
          {tag}
          {filter}
        />
      {/if}
      {#if chatReady}<button
          class="primary"
          aria-expanded={chat}
          onclick={() => (chat = !chat)}
        >
          {chat ? "收合對話" : "對話分析"}
        </button>{/if}
      {#if chatReady}
        <button
          title="每份逐字稿可指定一個優先開啟的判讀版本"
          onclick={() => change(current, current.final ? "unfinal" : "final")}
        >
          {current.final ? "取消定稿" : "設為定稿"}
        </button>
      {/if}
      {#if versions.length > 1}
        <label>
          判讀版本 <select
            aria-label="判讀版本"
            value={current.id}
            onchange={(e) => compare(Number(e.currentTarget.value))}
          >
            {#each versions as v}<option value={v.id}>
                A{v.id} · {modelName(v)} · {v.count} 個事件
              </option>{/each}
          </select>
        </label>
      {/if}
      {#if finishedText}
        <a class="action" href={libraryPath(current.version)}>
          開啟逐字稿與判讀設定
        </a>
        {#if !current.models?.only}<a
            class="action"
            href={"#events/" + current.id}
          >
            查看判讀 →
          </a>{/if}
      {:else if current.version}
        {#if current.asset}<a
            class="action"
            href={libraryPath(current.version)}
          >
            逐字稿
          </a>{/if}
        <button
          id="rejudge"
          onclick={() =>
            analyze(
              current.version,
              current.models?.only ? undefined : current,
            )}
        >
          {profile ? "沿用設定新增分析" : "新增分析"}
        </button>
      {/if}
      {#if !finishedText || current.models?.only}
        {#if current.mode === "live" && ["running", "queued"].includes(current.state)}
          <button
            disabled={current.finishing}
            onclick={() => change(current, "finish")}
          >
            {current.finishing ? "正在保存…" : "結束追錄並保存"}
          </button>
        {:else if ["running", "queued"].includes(current.state)}
          <button onclick={() => change(current, "cancel")}>暫停</button>
        {:else}
          {#if !["done", "waiting"].includes(current.state)}<button
              onclick={() => change(current, "retry")}
            >
              {current.mode === "live"
                ? "重新連線"
                : current.models?.only
                  ? "繼續轉錄"
                  : "繼續分析"}
            </button>{/if}
          {#if current.mode === "live" && current.state === "failed" && view.lines}
            <button onclick={() => change(current, "finish")}>
              保存已有逐字稿
            </button>
          {/if}
          {#if current.state === "done" && !current.cleared}<button
              onclick={() => change(current, "clear")}
            >
              移出近期
            </button>{/if}
          <button data-do="delete" onclick={() => change(current, "delete")}>
            {current.models?.only ? "刪除任務" : "刪除分析"}
          </button>
        {/if}{/if}
    </div>
  </div>
  {#if chatReady && (current.models?.editedFrom || versions.some((v) => v.final))}
    <div class="revision">
      {#if current.models?.editedFrom}
        <span>
          從 <a href={"#events/" + current.models.editedFrom}>
            A{current.models.editedFrom}
          </a>
          另存為 A{current.id}。
        </span>
      {/if}
      {#if current.final}
        此版為 T{current.version} 的定稿。
      {:else}
        {#each versions.filter((v) => v.final) as v}<a href={"#events/" + v.id}>
            查看定稿 A{v.id} →
          </a>
        {:else}確認內容後可設為定稿。{/each}
      {/if}
    </div>
  {/if}
  {#if current.mode === "rejudge" && !current.version}<p class="snapshot">
      舊資料保留原稿，來源版本未確認。
    </p>{/if}
  {#if live && analysis && !current.asset}
    <div class="live-pair">
      <a href={"#dashboard/" + live.id}>
        直播逐字稿 · {clock(live.stats?.duration ?? 0)}
      </a>
      <a href={"#events/" + analysis.id}>
        事件分析 A{analysis.id} · {#if partialSummary(analysis)}{partialSummary(
            analysis,
          )} ·
        {/if}{clock(analysis.stats?.liveThrough ?? 0)} →
      </a>
      <small>
        {#if live.state === "failed" || live.state === "cancelled"}{live.stage}
        {:else if analysis.state === "failed" || analysis.state === "cancelled"}判讀{labels[
            analysis.state
          ]}，追錄不受影響
        {:else if analysis.state === "running"}{analysis.stage}
        {:else if (live.stats?.liveThrough ?? 0) > (analysis.stats?.liveThrough ?? 0)}已備妥，等待判讀
        {:else}每 {live.models?.liveMinutes} 分鐘分析一次，另等 {live.models
            ?.after} 分鐘後文{/if}
      </small>
    </div>
  {/if}
  {#if profile}
    <details class="snapshot">
      <summary>{profile.name} · v{profile.revision}　{brief(profile)}</summary>
      <small>
        分析設定快照 · {current.models?.llm} · 規則版本 {current.models
          ?.engine ?? 1}
      </small>
      <Rules p={profile} readonly />
    </details>
  {/if}
  {#if current.state !== "done" || current.transcribeRetry || current.judgeRetry}<Stages
      job={current}
    />{/if}
  {#if err}
    <div class="snapshot" role="status">
      {ready ? "更新失敗，保留上次結果。" : "暫時無法載入。"}{err}　3
      秒後自動重試
    </div>
  {/if}
  {#if current.state === "waiting" && !streaming && !view.markers.length}<div
      class="empty"
    >
      等待 T{current.version} 發布逐字稿，完成後將自動開始分析。<a
        class="action"
        href={"#videos/" + current.video}
      >
        查看來源進度
      </a>
    </div>
  {:else if !ready}{#if !err}<div class="empty">載入任務…</div>{/if}
  {:else if current.mode === "live"}<LiveView job={current} {view} {toast} />
  {:else}
    <TimelineView
      job={current}
      discuss={chatReady ? discuss : undefined}
      {transcript}
      {view}
      bind:pane={
        () => pane,
        (p) => {
          selected = undefined;
          chosen = p;
          onPane?.(p);
          at = undefined;
          nextAt = undefined;
        }
      }
      {position}
    />

    {#if !transcript && !current.models?.only && pane !== "text" && (view.ready || view.markers.length || current.state === "done")}
      {#key pane}
        <Events
          job={current}
          {pane}
          targetAt={nextAt}
          discuss={chatReady ? () => discuss() : undefined}
          track={(second, m) => {
            selected = m;
            if (m) assistant?.setRange();
            at = second;
          }}
          items={visible}
          chapters={view.markers.filter((m) => m.type === "chapter")}
          ready={view.ready ?? 0}
          duration={view.duration ?? 0}
        >
          <div class="filters">
            {#if pane === "commands" && activeRules.length}
              <div class="rule-tabs">
                <button aria-pressed={!tag} onclick={() => (tag = "")}>
                  全部
                </button>
                {#each activeRules as r}
                  <button
                    class="tag"
                    data-color={r.color}
                    aria-pressed={tag === r.name}
                    onclick={() => (tag = r.name)}
                  >
                    {r.name} · {view.markers.filter((m) =>
                      m.tags?.includes(r.name),
                    ).length}
                  </button>
                {/each}
              </div>
            {:else if pane === "commands"}<div class="tabs">
                {#each filters as k}<button
                    data-filter={k}
                    class={{ active: filter === k }}
                    onclick={() => (filter = k)}
                  >
                    {types[k]}
                  </button>{/each}
              </div>{:else}<small>
                {pane === "highlight"
                  ? "AI 依逐字稿挑選，請回看原片確認。"
                  : "依主要話題與活動切換分章。"}
              </small>{/if}
            {#if (current.state === "done" || current.sections?.[pane]?.state === "done") && visible.length}<div
                class="actions"
              >
                <button onclick={() => output(current, true)}>
                  複製清單
                </button><button
                  data-do="csv"
                  onclick={() => output(current, false)}
                >
                  匯出 CSV
                </button>
              </div>{/if}
          </div>
        </Events>
      {/key}
    {/if}
  {/if}
</section>
{#if chat && openAnalysis}
  <ChatPanel
    bind:this={assistant}
    job={current}
    {language}
    {selected}
    target={selected ? view.markers.indexOf(selected) + 1 : 0}
    close={() => (chat = false)}
    {openAnalysis}
  />
{/if}

<style>
  .live-pair {
    display: flex;
    gap: 10px 20px;
    flex-wrap: wrap;
    align-items: center;
    padding: 13px 20px;
    background: #f5f4ff;
    color: var(--muted);
  }
  .live-pair a {
    color: var(--accent);
    font-size: 14px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }

  .revision {
    padding: 10px 20px;
    background: #f2f8f7;
    color: #265655;
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  .revision a {
    color: var(--accent);
    font-weight: 650;
  }
  .final {
    color: #14695b;
    background: #e1f6ed;
    padding: 2px 7px;
    border-radius: 5px;
  }
  .rule-tabs {
    display: flex;
    flex-wrap: wrap;
    gap: 7px;
  }
  .rule-tabs button {
    font-size: 13px;
    white-space: normal;
    padding: 5px 10px;
    border: 1px solid transparent;
  }
  .rule-tabs button[aria-pressed="true"] {
    border-color: currentColor;
  }
  .origin {
    display: block;
    font-size: 12px;
    color: var(--accent);
    font-weight: 650;
    margin-bottom: 5px;
  }
  .snapshot {
    padding: 12px 20px;
    border-bottom: 1px solid var(--border);
    background: #fafaff;
    font-size: 13px;
    color: var(--muted);
  }
  summary {
    cursor: pointer;
    color: var(--accent);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  details[open] summary {
    margin-bottom: 10px;
  }

  .identity {
    min-width: 0;
  }
  .actions {
    max-width: 100%;
  }
  .actions label {
    color: var(--muted);
    font-size: 13px;
    max-width: 100%;
  }
  .actions select {
    padding: 7px;
    max-width: min(260px, 100%);
    font-size: 13px;
    text-overflow: ellipsis;
  }
  .meta {
    display: block;
  }
</style>
