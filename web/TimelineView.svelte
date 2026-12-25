<script lang="ts">
  import {
    sectionNames,
    labels,
    api,
    clock,
    link,
    type Job,
    type Timeline,
    type Phrase,
    type Pane,
  } from "./api";
  let {
    job,
    transcript = false,
    view,
    pane = $bindable(),
    position,
    discuss,
  }: {
    job: Job;
    transcript?: boolean;
    view: Timeline;
    pane: Pane;
    position: number;
    discuss?: (start: number, end: number) => void;
  } = $props();
  let streaming = $derived(!!job.models?.liveMinutes && !job.asset);
  let profile = $derived(job.models?.profile);
  const sectionKeys = ["commands", "highlight", "chapter"] as const;
  let tabs = $derived(
    sectionKeys.filter(
      (k) =>
        view.markers.some((m) => m.type === k) ||
        (profile
          ? k === "commands"
            ? profile.commands
            : k === "highlight"
              ? profile.highlights
              : profile.chapters
          : k === "commands"
            ? !job.models?.only
            : job.models?.discover),
    ),
  );
  let selected = $state(-1);
  let showText = $derived(transcript || pane === "text" || job.models?.only);
  let total = $derived(view.total ?? 0),
    ready = $derived(view.ready ?? 0);
  let index = $derived(
    selected < 0 || selected >= ready ? ready - 1 : selected,
  );
  let lines = $state<Phrase[]>([]),
    err = $state(""),
    loading = $state(false);
  let pending = $derived(view.markers.filter((m) => m.pending).length);
  let highlights = $derived(
    view.markers.filter((m) => m.type === "highlight").length,
  );
  let chapters = $derived(
    view.markers.filter((m) => m.type === "chapter").length,
  );
  let confirmed = $derived(
    view.markers.length - pending - highlights - chapters,
  );
  let complete = $derived(job.state === "done" || (transcript && !!job.asset));
  let queued = $derived(job.state === "queued");
  const range = (i: number, end: number) =>
    clock(300 * i) + " – " + clock(Math.min(300 * (i + 1), end));
  let jobId = $derived(job.id);
  let source = $derived(view.source);
  let liveRevision = $derived(streaming ? job.revision : 0);
  let speed = $derived(
    view.workSeconds ? (view.audioSeconds ?? 0) / view.workSeconds : 0,
  );
  let remaining = $derived(Math.max(0, (view.duration ?? 0) - 300 * ready));
  $effect(() => {
    const current = index,
      id = jobId;
    void liveRevision;
    if (!source || !showText || current < 0) return;
    let active = true;
    err = "";
    loading = true;
    api<Phrase[]>("jobs/" + id + "/segments/" + current)
      .then((rows) => {
        if (active) lines = rows;
      })
      .catch((e) => {
        if (active) err = e.message;
      })
      .finally(() => {
        if (active) loading = false;
      });
    return () => {
      active = false;
    };
  });
  function pick(i: number) {
    selected = i;
    pane = "text";
  }
</script>

{#if !complete || showText}<div class="overview">
    {#if !complete}
      <div class="stage">
        <b class={{ failedText: job.state === "failed" }}>
          {streaming && job.state === "waiting"
            ? "已保存的結果可先查看，下播後會補完尾段。"
            : queued && position
              ? "佇列第 " + position + " 位 · 輪到時自動開始"
              : job.stage}
        </b>
      </div>
    {/if}
    {#if total}
      <div class="stats">
        <span><b>{ready} / {total}</b> 片段</span>
        <span>
          <b>{clock(Math.min(ready * 300, view.duration ?? 0))}</b>
          {streaming ? "本次逐字稿進度" : "已處理"}
        </span>
        <span><b>{view.lines}</b> 句逐字稿</span>
        {#if !transcript && view.ai && !profile}<span>
            <b>{view.reviewed} / {view.candidates}</b> 指令判讀
          </span>{/if}
        {#if !transcript && view.scanTotal && !profile}<span>
            <b>{view.scanned ?? 0} / {view.scanTotal}</b> 全片分析
          </span>{/if}
      </div>
      {#if source === "oMLX 語音"}
        <div
          class="speed"
          title="已完成片段的影片時長除以音訊解碼與 oMLX 轉錄耗時。每完成一段更新，不含下載與文字判讀。"
        >
          {#if speed > 0}
            <span>
              處理速度 <b>{speed.toFixed(speed < 0.1 ? 2 : 1)}×</b>（原速音訊）
            </span>
            <span>轉錄耗時 {clock(Math.ceil(view.workSeconds ?? 0))}</span>
            {#if remaining && job.state === "running"}
              <span>剩餘轉錄估計 {clock(Math.ceil(remaining / speed))}</span>
            {/if}
          {:else if !ready}完成第一段後顯示實測倍速{/if}
        </div>
      {/if}
      <div class="strip">
        {#each Array(total) as _, i}
          <button
            class={{
              ready: i < ready,
              current: showText && index === i,
              working: job.state === "running" && i === ready,
            }}
            disabled={i >= ready}
            aria-label={"第 " + (i + 1) + " 段 " + range(i, view.duration ?? 0)}
            title={range(i, view.duration ?? 0)}
            onclick={() => pick(i)}
          ></button>
        {/each}
      </div>
      <div class="legend">
        <span>00:00:00</span><span>點選已完成片段查看逐字稿</span><span>
          {clock(view.duration ?? 0)}
        </span>
      </div>
    {:else if !complete}
      <p>
        {job.state === "failed"
          ? "修正問題後可從上方續跑。"
          : job.state === "cancelled"
            ? "已保存先前進度。"
            : streaming
              ? "等第一段與後文轉錄完成，就會在這裡顯示分析結果。下播時會補完剩餘內容。"
              : "取得字幕或下載音訊後，每完成 5 分鐘就會在這裡顯示片段。"}
      </p>
    {/if}
  </div>
{/if}
{#if !transcript && (ready || view.markers.length || complete)}
  <div class="switch">
    {#each tabs as k}
      <button class={{ chosen: pane === k }} onclick={() => (pane = k)}>
        {sectionNames[k]} · {k === "highlight"
          ? highlights
          : k === "chapter"
            ? chapters
            : confirmed}
        {#if job.sections?.[k] && job.sections[k].state !== "done"}<small>
            {job.sections[k].state === "failed"
              ? "失敗"
              : job.sections[k].state === "waiting"
                ? "等待後文"
                : job.sections[k].state === "running"
                  ? job.sections[k].ready + "/" + job.sections[k].total
                  : labels[job.sections[k].state]}
          </small>{:else if k === "commands" && pending}（待判讀 {pending}）{/if}
      </button>
    {/each}
    {#if ready}<button
        class={{ chosen: !!showText }}
        onclick={() => (pane = "text")}
      >
        {streaming ? "本次逐字稿" : "完整逐字稿"} · {view.lines}
      </button>{/if}
  </div>
{/if}
{#if job.sections?.[pane]?.error}<div class="section-error">
    {job.sections[pane].error}
  </div>{/if}
{#if showText && ready}
  <div class="choose">
    <select aria-label="逐字稿片段" bind:value={selected}>
      <option value={-1}>跟隨最新片段</option>
      {#each Array(ready) as _, i}
        <option value={i}>{i + 1} · {range(i, view.duration ?? 0)}</option>
      {/each}
    </select>
    <small>第 {index + 1} 段　{range(index, view.duration ?? 0)}</small>
    {#if discuss}<button
        class="link"
        onclick={() =>
          discuss?.(
            index * 300,
            Math.min((index + 1) * 300, view.duration ?? (index + 1) * 300),
          )}
      >
        帶入對話
      </button>{/if}
  </div>
  {#if err}<div class="empty">{err}</div>
  {:else if loading}<div class="empty">載入片段…</div>
  {:else}
    {#each lines as line, i}
      <div
        class={[
          "phrase",
          {
            hit: view.markers.some(
              (m) =>
                m.at >= line.at &&
                m.at < (lines[i + 1]?.at ?? (index + 1) * 300) &&
                m.text.includes(line.text),
            ),
          },
        ]}
      >
        {#if job.vid}<a
            href={link(job.vid, line.at)}
            rel="noreferrer"
            target="_blank"
          >
            {clock(line.at)}
          </a>
        {:else}<span>{clock(line.at)}</span>{/if}
        <p>
          {#if line.suspect}<span class="tag" data-color="orange">
              疑似轉錄幻覺
            </span>
          {/if}{line.text}
        </p>
      </div>
    {:else}<div class="empty">這個片段沒有辨識到發言</div>{/each}
  {/if}
{/if}

<style>
  .section-error {
    padding: 12px 22px;
    font-size: 14px;
    background: #fff2ed;
    color: #a4391c;
    overflow-wrap: anywhere;
  }
  .speed {
    display: flex;
    gap: 4px 18px;
    flex-wrap: wrap;
    margin-top: 9px;
    font-size: 13px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .speed b {
    color: var(--accent);
    font-size: 15px;
  }
  .overview {
    padding: 18px 22px;
    background: linear-gradient(105deg, #fafaff, #f6f7fc);
    border-bottom: 1px solid var(--border);
  }
  .overview:empty {
    display: none;
  }
  .stage,
  .legend,
  .stats,
  .switch,
  .choose,
  .phrase {
    display: flex;
    gap: 12px;
    align-items: center;
    flex-wrap: wrap;
  }
  .stage,
  .legend,
  .choose {
    justify-content: space-between;
  }
  .stage {
    font-size: 14px;
  }
  .stage b {
    overflow-wrap: anywhere;
  }
  .failedText {
    color: #b94a28;
  }

  .chosen {
    color: var(--accent);
  }

  .stats {
    font-size: 13px;
    color: var(--muted);
    gap: 10px 20px;
  }
  .stats b {
    font-size: 15px;
    color: #242942;
    font-variant-numeric: tabular-nums;
  }
  .strip {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(6px, 1fr));
    gap: 4px;
    margin: 14px 0 4px;
  }
  .strip button {
    height: 15px;
    border: none;
    border-radius: 3px;
    background: #e1e3ef;
    opacity: 1;
    padding: 0;
    cursor: default;
  }
  .strip .ready {
    background: #927ff5;
    cursor: pointer;
  }
  .strip .working {
    background: #ccc4ff;
  }
  .strip .ready:hover,
  .strip .current {
    background: #5131d3;
  }
  .legend,
  .overview p {
    color: var(--muted);
    font-size: 12px;
    gap: 4px;
  }
  .switch {
    padding: 0 22px;
    gap: 22px;
    border-bottom: 1px solid var(--border);
  }
  .switch button {
    padding: 13px 0;
    border: none;
    border-radius: 0;
    border-bottom: 3px solid transparent;
    font-size: 14px;
  }
  .switch .chosen {
    border-color: var(--accent);
  }
  .choose {
    flex-wrap: wrap;
    padding: 14px 22px;
  }
  .choose select {
    max-width: 100%;
    font-size: 13px;
  }
  .phrase {
    padding: 12px 22px;
    border-top: 1px solid #edf0f5;
    align-items: baseline;
    flex-wrap: nowrap;
  }
  .phrase p {
    overflow-wrap: anywhere;
  }
  .phrase a,
  .phrase span {
    color: var(--accent);
    font: 600 14px monospace;
  }
  .hit {
    background: #f5f3ff;
    box-shadow: inset 3px 0 var(--accent);
  }
  @media (max-width: 600px) {
    .legend span:nth-child(2) {
      display: none;
    }
    .switch {
      gap: 8px;
    }
    .switch button {
      font-size: 12px;
    }
    .overview,
    .choose,
    .phrase {
      padding: 14px;
    }
  }
</style>
