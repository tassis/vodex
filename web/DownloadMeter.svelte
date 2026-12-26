<script lang="ts">
  import type { DownloadProgress } from "./api";
  import { downloadInfo } from "./workProgress";

  let { download }: { download: DownloadProgress } = $props();
  let info = $derived(downloadInfo(download));
</script>

<div class={["download", { stalled: info.stalled }]}>
  <div class="download-label">
    <b>音訊下載</b>
    <strong>{info.percentText}</strong>
  </div>
  {#if info.percent == null}
    <progress aria-label="音訊下載"></progress>
  {:else}
    <progress aria-label="音訊下載" max="100" value={info.percent}></progress>
  {/if}
  <div class="stats">
    <span>{info.amount}</span>
    {#if info.speed}<span>{info.speed}</span>{/if}
  </div>
  <small>{info.activity}</small>
</div>

<style>
  .download {
    display: grid;
    min-width: 0;
    gap: 5px;
    color: var(--accent);
    font-size: 13px;
    font-variant-numeric: tabular-nums;
  }
  .download-label,
  .stats {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 2px 10px;
  }
  .download-label {
    color: var(--ink, inherit);
  }
  .stats {
    color: var(--text, #374363);
    font-size: 12px;
  }
  small {
    color: var(--muted);
    font-size: 12px;
  }
  progress {
    display: block;
    width: 100%;
    height: 8px;
    margin: 0;
    accent-color: currentColor;
  }
  .stalled,
  .stalled small {
    color: #a94d0b;
  }
</style>
