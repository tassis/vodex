<script lang="ts">
  import { api } from "./api";

  const sources = {
    config: "自訂路徑",
    managed: "vodex 管理",
    path: "系統 PATH",
  };
  type Tool = {
    source: keyof typeof sources;
    name: string;
    path: string;
    version: string;
    error: string;
  };
  const purposes: Record<string, string> = {
    FFmpeg: "音訊解碼與直播切段",
    "Node.js": "執行 YouTube 播放器腳本",
    "yt-dlp": "取得影片資訊、字幕與音訊",
  };
  let dialog: HTMLDialogElement;
  let tools = $state<Tool[]>([]);
  let checking = $state(false);
  let updating = $state(false);
  let notice = $state("");
  let updateError = $state("");
  let error = $state("");
  let ready = $derived(tools.filter((tool) => !tool.error).length);

  async function check() {
    if (checking) return;
    checking = true;
    error = "";
    try {
      tools = await api<Tool[]>("tools/check", {});
    } catch (e) {
      tools = [];
      error = (e as Error).message || "無法取得健檢結果，請稍後再試";
    } finally {
      checking = false;
    }
  }

  async function updateDownloader() {
    if (checking || updating) return;
    updating = true;
    notice = "";
    updateError = "";
    try {
      const { version, changed } = await api<{
        version: string;
        changed: boolean;
      }>("tools/yt-dlp/update", {});
      notice = changed ? "已安裝 yt-dlp " + version : "已是最新版本 " + version;
      await check();
    } catch (e) {
      updateError = (e as Error).message || "更新失敗，請稍後再試";
    } finally {
      updating = false;
    }
  }

  function open() {
    dialog.showModal();
    if (!updating) {
      notice = updateError = "";
      void check();
    }
  }
</script>

<button type="button" aria-haspopup="dialog" onclick={open}>
  <svg
    width="18"
    height="18"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linejoin="round"
    stroke-linecap="round"
    aria-hidden="true"
  >
    <path d="M2 12h5l3-9 4 18 3-9h5" />
  </svg>
  環境健檢
</button>

<dialog bind:this={dialog} aria-labelledby="tool-title">
  <div class="heading">
    <h2 id="tool-title">環境健檢</h2>
    <button class="link" aria-label="關閉" onclick={() => dialog.close()}>
      ✕
    </button>
  </div>
  <div class="summary" role="status">
    {#if checking}
      <span class="spinner" aria-hidden="true"
      ></span>正在檢查伺服器上的媒體工具…
    {:else if error}
      <span class="issue">{error}</span>
    {:else}
      <strong class={{ issue: ready < tools.length }}>
        {ready} / {tools.length} 項可用
      </strong>
    {/if}
  </div>
  <ul aria-busy={checking}>
    {#each tools as tool (tool.name)}
      <li>
        <div class="line">
          <strong>{tool.name}</strong>
          <span class={["badge", { issue: !!tool.error }]}>
            {tool.error ? (tool.path ? "需處理" : "找不到") : "可用"}
          </span>
        </div>
        <div class="purpose">
          {purposes[tool.name]} · {sources[tool.source]}
        </div>
        {#if tool.version}<code>{tool.version}</code>{/if}
        {#if tool.path}<code class="path">{tool.path}</code>{/if}
        {#if tool.error}<div class="issue">{tool.error}</div>{/if}
        {#if tool.name === "yt-dlp"}
          <div class="update">
            <button
              type="button"
              onclick={updateDownloader}
              disabled={checking || updating}
            >
              {#if updating}<span class="spinner" aria-hidden="true"
                ></span>下載驗證中…
              {:else if tool.source === "managed"}更新 yt-dlp
              {:else}安裝 yt-dlp{/if}
            </button>
            <small>從 GitHub 取得穩定版。只更新 vodex 管理的檔案。</small>
          </div>
        {/if}
      </li>
    {/each}
  </ul>
  <div role="status" class={{ issue: !!updateError }}>
    {updateError || notice}
  </div>
  {#if ready < tools.length}
    <p>
      修正後可重新檢查。若變更服務的
      PATH，請先重啟服務。仍可匯入字幕與分析既有逐字稿。
    </p>
  {/if}
  <div class="bottom">
    <small>健檢不會下載影片或呼叫模型。</small>
    <button type="button" disabled={checking || updating} onclick={check}>
      {checking ? "檢查中…" : "重新檢查"}
    </button>
  </div>
</dialog>

<style>
  dialog {
    width: min(540px, 94vw);
  }
  .summary,
  .line,
  .bottom {
    display: flex;
    align-items: center;
    gap: 8px;
    justify-content: space-between;
  }
  .summary,
  p,
  .purpose,
  small {
    font-size: 13px;
    color: var(--muted);
  }
  .summary {
    margin-top: 12px;
    min-height: 22px;
    justify-content: flex-start;
    flex-wrap: wrap;
  }
  .summary strong {
    color: #147252;
    font-size: 14px;
  }
  ul {
    margin: 14px 0;
    border: 1px solid var(--border);
    border-radius: 12px;
    list-style: none;
    padding: 0;
  }
  ul[aria-busy="true"] {
    opacity: 0.55;
  }
  ul:empty {
    border: 0;
  }
  li {
    padding: 13px 16px;
  }
  li + li {
    border-top: 1px solid var(--border);
  }
  .badge {
    background: #e5f7ed;
    color: #146247;
    border-radius: 8px;
    padding: 2px 9px;
    font-size: 12px;
    font-weight: 650;
  }
  .badge.issue {
    background: #fff1dc;
  }
  .summary .issue,
  .issue {
    color: #944b0c;
  }
  div.issue {
    font-size: 13px;
    margin-top: 5px;
  }
  code {
    font: 13px/1.55 monospace;
    display: block;
    overflow-wrap: anywhere;
    margin-top: 4px;
  }
  .path {
    color: #59647c;
    margin-top: 0;
    font-size: 12px;
  }
  .update,
  .update button {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .update {
    margin-top: 10px;
    flex-wrap: wrap;
  }
  .update small {
    flex: 1 1 180px;
  }
  .bottom {
    margin-top: 14px;
  }
  .bottom button {
    flex-shrink: 0;
  }
  .spinner {
    height: 15px;
    width: 15px;
    border-radius: 50%;
    border: 2px solid var(--border);
    border-top-color: var(--accent);
    animation: rotate 0.8s linear infinite;
  }
  @keyframes rotate {
    to {
      transform: rotate(1turn);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .spinner {
      animation: none;
    }
  }
</style>
