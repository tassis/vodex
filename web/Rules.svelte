<script lang="ts">
  import RuleList from "./RuleList.svelte";
  import { convert } from "./profiles.svelte";
  import ContextRange from "./ContextRange.svelte";
  import type { Profile } from "./api";
  let {
    p = $bindable(),
    readonly = false,
  }: { p: Profile; readonly?: boolean } = $props();
  let sharedLength = $derived(Array.from(p.sharedPrompt ?? "").length);
</script>

<fieldset disabled={readonly}>
  {#if !readonly || p.sharedPrompt}
    <section class="shared">
      <label>
        共用 Prompt（選填）
        <textarea
          rows="4"
          bind:value={p.sharedPrompt}
          placeholder={"常駐觀眾「阿澄」有時會被轉錄成「阿成」，確定是同一人時統一寫作阿澄。\n標題保留遊戲術語，摘要優先交代笑點的起因。"}
        ></textarea>
      </label>
      <div class="hint">
        <small>
          套用到規則擷取、精彩時刻、章節、對話和潤飾。逐字稿與原句保持不變。
        </small>
        <small class={{ excess: sharedLength > 2000 }}>
          {sharedLength.toLocaleString()} / 2,000
        </small>
      </div>
    </section>
  {/if}
  <section>
    {#if p.rules}
      <RuleList bind:rules={p.rules} {readonly} />
    {:else}
      {#if !readonly}<button
          type="button"
          class="link"
          onclick={() => (p.rules = convert(p))}
        >
          改用多條自訂擷取規則
        </button>{/if}
      <label class="check">
        <input type="checkbox" bind:checked={p.commands} />舊版剪輯與時間軸指令
      </label>
      {#if p.commands}
        <label>
          搜尋方式<select bind:value={p.full}>
            <option value={false}>關鍵字篩選後判讀</option><option value={true}>
              全文語意分析
            </option>
          </select>
        </label>
        {#if p.full}<small>
            逐段閱讀全文，能找到未含關鍵字的指令，耗時較長。
          </small>
        {:else}<label>
            補充關鍵字<input
              placeholder="例：留著、收進精華（逗號分隔）"
              bind:value={p.keywords}
            />
          </label>
          <small>
            含內建剪輯及時間軸詞彙。只有命中候選的發言才會送給模型。
          </small>{/if}
        <label>
          自訂指令類別<input
            placeholder="例：小編待辦、活動提醒"
            bind:value={p.categories}
          />
        </label>
        <label>
          判讀需求（Prompt）<textarea
            rows="4"
            bind:value={p.prompt}
            placeholder="例：主播說「這段留著」且上下文指向剪輯時也要收錄。排除念留言或撤回的要求。"
          ></textarea>
        </label>
        <ContextRange
          label="前後文"
          bind:before={p.before}
          bind:after={p.after}
        />
      {/if}
    {/if}
  </section>
  <section>
    <label class="check">
      <input type="checkbox" bind:checked={p.highlights} />精彩時刻
    </label>
    {#if p.highlights}<label>
        偏好事件<input
          bind:value={p.preference}
          placeholder="例：意外翻盤、爆笑互動、個人故事"
        />
      </label>
      <label>
        收錄門檻<select bind:value={p.threshold}>
          {#each ["寬鬆", "標準", "嚴格"] as t}<option>{t}</option>{/each}
        </select>
      </label>{/if}
  </section>
  <section>
    <label class="check">
      <input type="checkbox" bind:checked={p.chapters} />章節時間軸
    </label>
    {#if p.chapters}<label>
        細緻程度<select bind:value={p.detail}>
          <option value="粗略">粗略 · 約 20–30 分鐘</option><option
            value="標準"
          >
            標準 · 約 5–15 分鐘
          </option><option value="詳細">詳細 · 約 1–5 分鐘</option>
        </select>
      </label>
      <small>依話題轉折分章，時長僅供參考。</small>
      <label>
        分章需求（選填）<textarea
          rows="2"
          bind:value={p.chapterPrompt}
          placeholder="例如每次主持人交接都要開新章。"></textarea>
      </label>{/if}
  </section>
  {#if !(p.rules ? p.rules.some((r) => r.enabled) : p.commands) && !p.highlights && !p.chapters}<p
      role="alert"
    >
      請至少選一項分析，或改選只保存逐字稿。
    </p>{/if}
</fieldset>

<style>
  fieldset {
    padding: 0;
    border: 0;
    min-width: 0;
    margin: 8px 0;
  }
  section {
    padding: 12px 15px;
    background: #f6f7fc;
    border-radius: 10px;
    margin-top: 7px;
  }
  label {
    font-size: 13px;
    display: block;
    font-weight: 550;
    margin: 10px 0 4px;
  }
  .shared label {
    margin-top: 0;
    font-size: 14px;
  }
  .shared textarea {
    line-height: 1.55;
  }
  .hint {
    display: flex;
    gap: 10px;
    justify-content: space-between;
    align-items: baseline;
  }
  .hint small:last-child {
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .hint .excess {
    color: #ad460e;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: 14px;
    margin: 0;
  }
  input[type="checkbox"] {
    width: 16px;
    height: 16px;
  }
  input:not([type="checkbox"]),
  textarea,
  select {
    display: block;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: 8px;
    font: inherit;
    font-weight: 400;
    background: white;
    color: inherit;
    margin-top: 5px;
    width: 100%;
  }
  textarea {
    resize: vertical;
  }
  small {
    color: var(--muted);
  }
  p {
    color: #ad460e;
  }
</style>
