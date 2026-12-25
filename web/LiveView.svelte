<script lang="ts">
  import { onMount, tick } from "svelte";
  import { api, clock, type Job, type Timeline, type Phrase } from "./api";
  let {
    job,
    view,
    toast,
  }: { job: Job; view: Timeline; toast: (msg: string) => void } = $props();
  let now = $state(Date.now()),
    url = $state(""),
    busy = $state(false);
  let countdown = $derived(
    Math.max(0, Math.ceil(((job.waitingSince ?? 0) + 600000 - now) / 1000)),
  );
  let waiting = $derived(
    job.state === "running" && job.waitingSince && !job.finishing,
  );
  let lines = $state<Phrase[]>([]),
    err = $state(""),
    selected = $state(-1);
  let body = $state<HTMLDivElement>();
  let pages = $derived(view.ready ?? 0),
    index = $derived(selected === -1 ? pages - 1 : selected);
  let id = $derived(job.id),
    revision = $derived(view.liveChunks);
  let follow = $state(true);
  onMount(() => {
    const t = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(t);
  });
  async function bottom() {
    await tick();
    if (body) body.scrollTop = body.scrollHeight;
  }
  $effect(() => {
    const page = index,
      jobID = id,
      tail = selected === -1;
    if (!revision || page < 0) return;
    let active = true;
    const get = (p: number) =>
      api<Phrase[]>("jobs/" + jobID + "/segments/" + p);
    Promise.all(tail && page > 0 ? [get(page - 1), get(page)] : [get(page)])
      .then((rows) => {
        if (active) {
          lines = rows.flat();
          err = "";
          if (tail && follow) void bottom();
        }
      })
      .catch((e) => {
        if (active) err = e.message;
      });
    return () => {
      active = false;
    };
  });
  async function resume(e: SubmitEvent) {
    e.preventDefault();
    if (busy || !url.trim()) return;
    busy = true;
    try {
      await api("jobs/" + id + "/resume-live", { url: url.trim() });
      url = "";
      toast("正在連線到復播網址");
    } catch (e) {
      toast((e as Error).message);
    } finally {
      busy = false;
    }
  }
</script>

<div class="status">
  <div class="row">
    <b>
      <span
        class={[
          "dot",
          {
            done: !waiting && job.state === "running",
            failed: waiting || job.state === "failed",
          },
        ]}
      ></span>
      {job.finishing && job.state === "running"
        ? "結束追錄，正在保存"
        : waiting
          ? "等待復播"
          : job.stage}
    </b>
    <a
      href={"https://www.youtube.com/watch?v=" + job.vid}
      target="_blank"
      rel="noreferrer"
    >
      開啟直播 ↗
    </a>
  </div>
  <div class="stats">
    <span>已記錄至 <b>{clock(view.duration ?? 0)}</b></span>
    <span>{view.lines ?? 0} 句逐字稿</span>
    {#if view.liveGaps?.length}<span>{view.liveGaps.length} 處中斷</span>{/if}
  </div>
  {#if waiting}
    <div class="wait">
      <strong>自動重連中 · 剩餘 {clock(countdown).slice(3)}</strong>
      <p>
        原網址復播就會繼續記錄。若主播換了網址，可在下方接續。逾時會自動保存已有逐字稿。
      </p>
      <form onsubmit={resume}>
        <input
          class="search"
          aria-label="復播網址"
          placeholder="貼上新的 YouTube 直播網址"
          bind:value={url}
        />
        <button class="primary" disabled={busy || !url.trim()}>接續追錄</button>
      </form>
    </div>
  {:else if job.state === "running" && !job.finishing}
    <small>每約 30 秒轉錄一段，模型忙碌時會延後。關閉網頁仍會繼續追錄。</small>
  {/if}
</div>
<div class="row tools">
  <select
    aria-label="直播逐字稿片段"
    bind:value={selected}
    onchange={() => {
      follow = true;
      if (body) body.scrollTop = 0;
    }}
  >
    <option value={-1}>跟隨最新發言</option>
    {#each Array(pages) as _, i}<option value={i}>
        {clock(i * 300)} – {clock(Math.min((i + 1) * 300, view.duration ?? 0))}
      </option>{/each}
  </select>
  {#if !follow || selected !== -1}<button
      class="link"
      onclick={() => {
        selected = -1;
        follow = true;
        void bottom();
      }}
    >
      回到最新 ↓
    </button>{/if}
  <small>時間從追錄開始起算</small>
</div>
<div
  class="stream"
  bind:this={body}
  onscroll={() => {
    if (body && selected === -1)
      follow = body.scrollHeight - body.scrollTop - body.clientHeight < 32;
  }}
>
  {#if err}<div class="empty">{err}</div>
  {:else}
    {#each lines as line}
      <div class={["sentence", { gap: line.text.startsWith("〔追錄中斷") }]}>
        <time>{clock(line.at)}</time>
        <p>
          {#if line.suspect}<span class="tag" data-color="orange">
              疑似轉錄幻覺
            </span>
          {/if}{line.text}
        </p>
      </div>
    {:else}<div class="empty">
        {job.state === "running" && !revision
          ? "等待第一段逐字稿…"
          : "這段時間沒有已記錄的發言"}
      </div>{/each}
  {/if}
</div>

<style>
  .status,
  .tools,
  .sentence {
    padding: 14px 22px;
  }
  .status {
    background: #f9f9ff;
    overflow-wrap: anywhere;
  }
  .stats,
  .sentence,
  form {
    display: flex;
    gap: 12px;
    align-items: baseline;
  }
  .stats,
  .row,
  form {
    flex-wrap: wrap;
  }
  .stats {
    color: var(--muted);
    margin: 9px 0;
    font-size: 14px;
  }
  a,
  time,
  .stats b {
    color: var(--accent);
    font-size: 14px;
  }
  .wait,
  .gap {
    background: #fff5e6;
    color: #96521a;
  }
  .wait {
    padding: 15px;
    border-radius: 10px;
    font-size: 14px;
  }
  .wait p {
    margin: 6px 0 12px;
  }
  form input {
    flex: 1 1 210px;
  }
  .tools select {
    max-width: 100%;
    font-size: 13px;
  }
  .stream {
    overflow: auto;
    max-height: 460px;
  }
  .sentence {
    border-top: 1px solid var(--border);
    padding-block: 10px;
    overflow-wrap: anywhere;
  }
  time {
    font: 600 13px monospace;
    white-space: nowrap;
  }
  @media (max-width: 600px) {
    .status,
    .tools,
    .sentence {
      padding: 12px;
    }
  }
</style>
