<script lang="ts">
  let {
    speech,
    language,
    scanning,
    error,
    rescan,
  }: {
    speech: string[];
    language: string[];
    scanning: boolean;
    error: string;
    rescan: () => Promise<void>;
  } = $props();
  let dialog: HTMLDialogElement;
</script>

<button type="button" aria-haspopup="dialog" onclick={() => dialog.showModal()}>
  <svg
    width="17"
    height="17"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
  >
    <path d="m12 3 10 5-10 5L2 8zM2 12l10 5 10-5M2 16l10 5 10-5" />
  </svg>
  模型清單
</button>
<dialog bind:this={dialog} aria-label="模型清單">
  <div class="heading">
    <h2>oMLX 模型清單</h2>
    <button class="link" aria-label="關閉" onclick={() => dialog.close()}>
      ✕
    </button>
  </div>
  <p>連線由伺服器管理。建立任務時可以選擇模型。</p>
  <div class="actions">
    <button type="button" disabled={scanning} onclick={rescan}>
      {scanning ? "掃描中…" : "重新掃描模型"}
    </button>
    <small class={{ warning: !!error }} role="status">
      {scanning
        ? "正在取得清單…"
        : error ||
          "已連線 · " + (speech.length + language.length) + " 個可用模型"}
    </small>
  </div>
  {#if !error}
    {@render group("語音轉錄", speech)}
    {@render group("文字判讀", language)}
  {/if}
</dialog>

{#snippet group(title: string, ids: string[])}
  <h3>{title} · {ids.length}</h3>
  <ul>
    {#each ids as id}<li>{id}</li>{:else}<li>
        {scanning ? "掃描中…" : "沒有可用模型"}
      </li>{/each}
  </ul>
{/snippet}

<style>
  p {
    color: var(--muted);
    font-size: 14px;
  }
  h3 {
    font-size: 14px;
    margin-top: 18px;
  }
  ul {
    max-height: 155px;
    overflow: auto;
    margin: 6px 0 0;
    padding: 8px 14px;
    background: #f7f7fb;
    border-radius: 9px;
    font: 13px/1.8 monospace;
    list-style: none;
    overflow-wrap: anywhere;
  }
</style>
