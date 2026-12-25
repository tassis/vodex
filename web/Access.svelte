<script lang="ts">
  import { onMount } from "svelte";
  import { api } from "./api";

  const login = location.pathname === "/login";
  type Needs = { provider: boolean; password: boolean };
  let needs = $state<Needs>();
  let token = $state(
    new URLSearchParams(location.hash.slice(1)).get("token") ?? "",
  );
  let endpoint = $state("");
  let secret = $state("");
  let password = $state("");
  let confirm = $state("");
  let error = $state("");
  let busy = $state(false);
  let done = $state(false);

  onMount(() => {
    if (login) return;
    if (location.hash) history.replaceState(null, "", "/setup");
    api<Needs>("setup")
      .then((value) => (needs = value))
      .catch(() => {
        error = "無法取得設定狀態，請重新整理頁面或回到工作台。";
      });
  });

  async function signIn(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    error = "";
    try {
      await api("login", { password });
      password = "";
      const check = await fetch("/api/config", {
        headers: { Accept: "application/json", "X-YT-Marker": "1" },
      });
      if (!check.ok) {
        throw new Error(
          "無法保留登入狀態。請允許本站使用 Cookie，或在獨立的瀏覽器分頁開啟工作台。",
        );
      }
      location.replace("/" + location.hash);
    } catch (e) {
      busy = false;
      password = "";
      error =
        e instanceof Error && !(e instanceof SyntaxError)
          ? e.message
          : "無法登入，請確認工作台連線後再試。";
    }
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (busy || !needs) return;
    if (needs.password && password !== confirm) {
      error = "兩次輸入的管理員密碼不一致。";
      return;
    }
    busy = true;
    error = "";
    try {
      await api("setup", {
        token: token.trim(),
        endpoint: endpoint.trim(),
        secret: secret.trim(),
        password,
        confirm,
      });
      token = secret = password = confirm = "";
      done = true;
    } catch (e) {
      error =
        e instanceof SyntaxError
          ? "無法完成設定，請重新整理頁面確認狀態。"
          : (e as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head>
  <title>{login ? "登入" : "首次設定"} · YT Marker</title>
</svelte:head>
<main class="setup">
  <div class="card">
    <div class="brand">
      <svg width="34" height="34" viewBox="0 0 36 36" aria-hidden="true">
        <rect width="36" height="36" rx="11" fill="#6345ec" />
        <path
          d="M9 16v5m5-10v15m5-18v20m5-15v10m5-7v4"
          stroke="white"
          stroke-width="2.6"
          stroke-linecap="round"
        />
      </svg>YT Marker
    </div>
    {#if login}
      <h1>登入工作台</h1>
      <form onsubmit={signIn} method="post">
        <label>
          帳號<input autocomplete="username" value="admin" readonly />
        </label>
        <label>
          工作台密碼<input
            type="password"
            autocomplete="current-password"
            placeholder="輸入管理員密碼"
            bind:value={password}
            required
          />
        </label>
        <p>
          請使用首次設定時為 admin 建立的密碼。oMLX Secret 僅供模型連線使用。
        </p>
        {#if error}<div role="alert">{error}</div>{/if}
        <button class="primary" disabled={busy}>
          {busy ? "登入中…" : "登入"}
        </button>
      </form>
    {:else if done}
      <h1>工作台已就緒</h1>
      <p>
        請使用帳號 <strong>admin</strong> 和工作台密碼登入。登入後會自動掃描 oMLX
        模型。
      </p>
      <a href="/" class="primary">前往工作台 →</a>
    {:else}
      <h1>首次設定</h1>
      {#if needs}
        <form onsubmit={submit} method="post" autocomplete="off">
          <label>
            一次性設定碼
            <input
              type="password"
              bind:value={token}
              autocomplete="off"
              placeholder="貼上設定碼"
              required
            />
          </label>
          <p>
            使用啟動時的設定連結可自動填入，或從伺服器資料目錄的 <code>
              setup.token
            </code> 取得。
          </p>
          {#if needs.provider}
            <section>
              <h2>連接 oMLX</h2>
              <label>
                API Endpoint
                <input
                  type="url"
                  bind:value={endpoint}
                  placeholder="http://192.168.1.20:8000/v1"
                  required
                  spellcheck="false"
                />
              </label>
              <label>
                API Secret
                <input
                  type="password"
                  bind:value={secret}
                  placeholder="輸入金鑰，省略 Bearer 前綴"
                  autocomplete="off"
                  required
                />
              </label>
              <p>
                連線設定會寫入伺服器的設定檔。後續修改請編輯該檔案並重啟服務。
              </p>
            </section>
          {:else}
            <div class="existing">✓ 沿用伺服器的 oMLX 連線設定</div>
          {/if}
          {#if needs.password}
            <section>
              <h2>工作台登入 <span>帳號 admin</span></h2>
              <div class="pair">
                <label>
                  管理員密碼
                  <input
                    type="password"
                    bind:value={password}
                    autocomplete="new-password"
                    required
                  />
                </label>
                <label>
                  確認密碼
                  <input
                    type="password"
                    bind:value={confirm}
                    autocomplete="new-password"
                    required
                  />
                </label>
              </div>
              <p>
                請使用獨立密碼，最多 72 個 UTF-8 位元組。日後可用 <code>
                  set-password
                </code> 重設。
              </p>
            </section>
          {:else}
            <div class="existing">✓ 沿用 admin 的工作台密碼</div>
          {/if}
          {#if error}<div role="alert">{error}</div>{/if}
          <button class="primary" disabled={busy}>
            {busy ? "正在啟動工作台…" : "儲存並啟動工作台 →"}
          </button>
        </form>
      {:else if error}
        <div role="alert">{error} <a href="/">回到工作台</a></div>
      {:else}
        <p>正在讀取設定狀態…</p>
      {/if}
    {/if}
  </div>
</main>

<style>
  .setup {
    min-height: 100dvh;
    display: grid;
    place-items: center;
    padding: 28px 16px;
  }
  .card {
    background: white;
    width: min(100%, 580px);
    min-width: 0;
    padding: 30px 36px 34px;
    border: 1px solid var(--border);
    border-radius: 20px;
    box-shadow: 0 12px 44px #2721510b;
  }
  .brand {
    font-size: 20px;
  }
  h1 {
    margin: 18px 0 12px;
    font-size: 26px;
  }
  section,
  .existing {
    margin-top: 20px;
    border-top: 1px solid var(--border);
    padding-top: 18px;
  }
  h2 {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  h2 span,
  .existing {
    color: var(--accent);
    font-weight: 600;
    font-size: 14px;
  }
  label {
    display: grid;
    gap: 6px;
    font-size: 14px;
    font-weight: 600;
    margin-top: 12px;
    min-width: 0;
  }
  input {
    min-width: 0;
    width: 100%;
    padding: 10px 12px;
    border-radius: 9px;
    font-weight: 400;
    border: 1px solid #d5d9e7;
    background: #fcfcfe;
    font-size: 16px;
  }
  input[readonly] {
    color: var(--muted);
    background: #f3f4f9;
  }
  input::placeholder {
    font-size: 14px;
    color: #778096;
  }
  .pair {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 14px;
  }
  p {
    margin-top: 8px;
    font-size: 13px;
    color: #606a80;
    line-height: 1.65;
  }
  .primary {
    display: flex;
    justify-content: center;
    align-items: center;
    margin-top: 22px;
    width: 100%;
    height: 46px;
    font-size: 15px;
    border-radius: 10px;
    color: white;
    background: var(--accent);
    font-weight: 600;
  }
  [role="alert"] {
    margin-top: 16px;
    padding: 10px 12px;
    background: #fff0ee;
    color: #a53126;
    font-size: 14px;
    border-radius: 8px;
  }
  @media (max-width: 540px) {
    .card {
      padding: 22px 18px;
    }
    .setup {
      padding: 12px;
    }
    .pair {
      grid-template-columns: 1fr;
      gap: 0;
    }
  }
</style>
