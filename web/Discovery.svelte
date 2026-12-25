<script lang="ts">
  let { enabled = $bindable() }: { enabled: boolean } = $props();
</script>

<label>
  <input type="checkbox" bind:checked={enabled} />
  <span>
    <b>全片分析</b> · 精彩片段與整場章節
    <small>
      {enabled
        ? "AI 會逐段閱讀整份逐字稿，長片需要更多時間。"
        : "只判讀剪輯、記時間等指令。"}
    </small>
  </span>
</label>

<style>
  label {
    display: flex;
    gap: 8px;
    align-items: flex-start;
    font-size: 14px;
    cursor: pointer;
    margin: 14px 0;
  }
  input {
    width: 16px;
    height: 16px;
    flex: none;
    margin: 3px 0 0;
  }
  small {
    display: block;
    margin-top: 2px;
  }
</style>
