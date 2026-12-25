<script lang="ts">
  let {
    before = $bindable(3),
    after = $bindable(2),
    label = "判讀範圍",
  }: { before: number; after: number; label?: string } = $props();
</script>

<div class="ranges">
  <span>{label}</span>
  <label>
    往前<select bind:value={before}>
      {#each [1, 2, 3, 4, 5] as n}<option value={n}>{n} 分鐘</option>{/each}
    </select>
  </label>
  <label>
    往後<select bind:value={after}>
      {#each [1, 2, 3, 4, 5] as n}<option value={n}>{n} 分鐘</option>{/each}
    </select>
  </label>
</div>

<style>
  .ranges,
  .ranges label {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-size: 13px;
    font-weight: 500;
    color: #58617a;
  }
  .ranges {
    flex-wrap: wrap;
    margin: 12px 0;
    gap: 14px;
  }
  select {
    width: auto;
    padding: 5px 8px;
    font-size: 13px;
    color: #28284d;
    border-radius: 7px;
  }
  @media (max-width: 500px) {
    .ranges span {
      width: 100%;
    }
    .ranges {
      gap: 8px;
    }
  }
</style>
