<script lang="ts">
  import type { Job, Marker, Pane } from "./api";
  let {
    job,
    markers,
    visible,
    pane,
    tag,
    filter,
  }: {
    job: Job;
    markers: Marker[];
    visible: Marker[];
    pane: Pane;
    tag: string;
    filter: string;
  } = $props();
  let dialog = $state<HTMLDialogElement>();
  let scope = $state("all");
  const names = {
    chapter: "章節",
    highlight: "精彩時刻",
    commands: "規則擷取",
    text: "逐字稿",
  };
  function ready(key: Pane) {
    return job.state === "done" || job.sections?.[key]?.state === "done";
  }
  let completed = $derived(
    markers.filter(
      (m) =>
        !m.pending &&
        ready(
          m.type === "chapter" || m.type === "highlight" ? m.type : "commands",
        ),
    ).length,
  );
  let currentCount = $derived(
    pane !== "text" && ready(pane)
      ? visible.filter((m) => !m.pending).length
      : 0,
  );
  let url = $derived.by(() => {
    const q = new URLSearchParams();
    if (scope === "current") {
      q.set("section", pane);
      if (pane === "commands" && tag) q.set("tag", tag);
      if (pane === "commands" && filter !== "all") q.set("filter", filter);
    }
    return (
      "/api/jobs/" + job.id + "/guide.html" + (q.size ? "?" + q.toString() : "")
    );
  });
</script>

{#if completed}
  <button
    class="export"
    onclick={() => {
      scope = "all";
      dialog?.showModal();
    }}
  >
    匯出 HTML
  </button>
  <dialog bind:this={dialog} aria-label="匯出補檔指南">
    <div class="heading">
      <h2>匯出補檔指南</h2>
      <button
        class="link"
        aria-label="關閉匯出"
        onclick={() => dialog?.close()}
      >
        關閉
      </button>
    </div>
    <strong>A{job.id}{job.final ? " · 定稿" : ""}　{job.title}</strong>
    <label>
      匯出範圍
      <select bind:value={scope}>
        <option value="all">
          {job.state === "done" ? "整份分析" : "所有已完成的項目"} · {completed} 筆
        </option>
        {#if currentCount}
          <option value="current">
            目前清單 · {names[pane]}{pane === "commands" && tag
              ? " · " + tag
              : ""} · {currentCount} 筆
          </option>
        {/if}
      </select>
    </label>
    <p>
      下載後可以離線挑選片段、修改標題與時間、複製留言，或另存 HTML 繼續編輯。{job.vid
        ? "點時間會連上 YouTube 播放。"
        : "這份稿沒有影片連結，會保留時間標記。"}
    </p>
    {#if job.state !== "done"}<p>尚未完成的分析項目不會匯出。</p>{/if}
    <div class="actions">
      <a class="action" href={url} target="_blank" rel="noopener noreferrer">
        預覽指南 ↗
      </a>
      <a
        class="action download"
        href={url + (url.includes("?") ? "&" : "?") + "download=1"}
        download
      >
        下載 HTML
      </a>
    </div>
  </dialog>
{/if}

<style>
  .export {
    color: var(--accent);
    font-weight: 650;
  }
  strong {
    display: block;
    font-size: 14px;
    overflow-wrap: anywhere;
  }
  select {
    display: block;
    width: 100%;
    padding: 9px 12px;
    margin-top: 6px;
  }
  p {
    font-size: 14px;
    color: var(--muted);
    line-height: 1.65;
  }
  .actions {
    justify-content: flex-end;
    flex-wrap: wrap;
    margin-top: 20px;
  }
  .download {
    background: var(--accent);
    border-color: var(--accent);
    color: white;
  }
  .download:hover {
    background: var(--accent);
    color: white;
    filter: brightness(0.93);
  }
</style>
