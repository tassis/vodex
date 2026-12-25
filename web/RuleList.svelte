<script lang="ts">
  import { tick } from "svelte";
  import type { Rule } from "./api";
  import { colors, newRule, suggestion } from "./profiles.svelte";
  import ContextRange from "./ContextRange.svelte";
  let {
    rules = $bindable(),
    readonly = false,
  }: { rules: Rule[]; readonly?: boolean } = $props();
  let container: HTMLDivElement;
  async function add() {
    rules = [...rules, newRule()];
    await tick();
    container.querySelector<HTMLDetailsElement>("details:last-child")!.open =
      true;
    container
      .querySelector<HTMLInputElement>("details:last-child input[type=text]")
      ?.focus();
  }
</script>

<div class="barline">
  <strong>擷取規則 · {rules.filter((r) => r.enabled).length} 啟用</strong>
  {#if !readonly}<button type="button" class="link" onclick={add}>
      ＋ 新增規則
    </button>{/if}
</div>
<small>
  用一句話描述想找的情境即可。AI 會逐段閱讀全文，同一句可以符合多條規則。
</small>
<div bind:this={container}>
  {#each rules as rule, i (rule)}
    <details>
      <summary>
        <span class="tag" data-color={rule.color}>{rule.name || "新規則"}</span>
        {rule.enabled
          ? rule.keywords
            ? "關鍵字篩選"
            : "全文語意判讀"
          : "已停用"}
      </summary>
      <div class="barline">
        <label class="toggle">
          <input type="checkbox" bind:checked={rule.enabled} />啟用
        </label>
        <label>
          標籤顏色 <select bind:value={rule.color}>
            {#each Object.entries(colors) as [key, name]}<option value={key}>
                {name}
              </option>{/each}
          </select>
        </label>
        {#if !readonly}<button
            type="button"
            class="link remove"
            onclick={() => (rules = rules.filter((_, k) => k !== i))}
          >
            移除規則
          </button>{/if}
      </div>
      <label>
        想找的情境（同時作為標籤）<input
          type="text"
          maxlength="80"
          placeholder="例如：主播希望能幫忙紀錄時間點"
          bind:value={rule.name}
        />
      </label>
      <label>
        補充條件（Prompt，選填）<textarea
          rows="4"
          maxlength="1400"
          placeholder="找出由觀眾接手主持的交接過程，排除單純開玩笑的邀請。"
          bind:value={rule.prompt}></textarea>
      </label>
      {#if !readonly && suggestion(rule.name) && rule.prompt !== suggestion(rule.name)?.prompt}
        <button
          type="button"
          class="link"
          onclick={() => {
            if (
              !rule.prompt ||
              confirm("將以新版預設條件取代這條規則的補充文字，繼續嗎？")
            )
              rule.prompt = suggestion(rule.name)!.prompt;
          }}
        >
          帶入預設補充條件
        </button>
      {/if}
      <label>
        關鍵字預篩（選填）<input
          type="text"
          bind:value={rule.keywords}
          placeholder="留空讓 AI 閱讀全文，多個詞以逗號分隔"
        />
      </label>
      {#if !readonly}
        {#if rule.keywords}<button
            type="button"
            class="link"
            onclick={() => (rule.keywords = "")}
          >
            清空並改用全文判讀
          </button>
        {:else if suggestion(rule.name)}<button
            class="link"
            type="button"
            onclick={() =>
              (rule.keywords = suggestion(rule.name)!.suggestedKeywords)}
          >
            帶入建議關鍵字
          </button>{/if}
      {/if}
      <small>
        簡繁擇一即可。填寫後只送出含任一關鍵字的區段，速度較快，但可能漏掉轉錄誤字或不同說法。
      </small>
      <ContextRange
        label="前後文"
        bind:before={rule.before}
        bind:after={rule.after}
      />
    </details>
  {/each}
</div>

<style>
  .barline {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
    flex-wrap: wrap;
  }
  button,
  label,
  summary {
    font-size: 13px;
  }
  .remove {
    color: #ab412d;
  }
  details {
    padding: 10px 12px;
    border-radius: 10px;
    background: white;
    border: 1px solid var(--border);
    margin-top: 8px;
  }
  summary {
    cursor: pointer;
    color: var(--muted);
    overflow-wrap: anywhere;
  }
  label {
    display: block;
    margin-top: 9px;
  }
  .toggle {
    display: flex;
  }
  input[type="text"],
  textarea {
    display: block;
    width: 100%;
    border: 1px solid var(--border);
    border-radius: 8px;
    font: inherit;
    font-weight: 400;
    padding: 8px;
    margin-top: 4px;
    resize: vertical;
  }
  select {
    padding: 5px;
  }
</style>
