# YT Marker 部署指南

適用於 **Linux x86-64（amd64）**，已在 Ubuntu 24.04 驗證。工作台主機執行 `yt-marker`，語音與文字模型由另外運行的 oMLX 提供。oMLX 可以留在 Mac 上。

## 1. 準備檔案

如果收到 `yt-marker-linux-amd64.tar.gz`，先在目標主機解壓，進入解壓後的目錄並核對檔案。

```sh
tar -xzf yt-marker-linux-amd64.tar.gz
cd yt-marker-linux-amd64
sha256sum -c SHA256SUMS
```

若直接收到執行檔，請在該檔案所在的目錄開始安裝。用 `uname -m` 確認顯示 `x86_64`。ARM 主機及 macOS 需要其他版本。

主程式採靜態連結，內嵌網頁、SQLite 和語音活動偵測模型。請在**執行 YT Marker 的 Linux 主機**安裝下列工具，讓服務帳號能透過 `PATH` 執行。工作台不會下載或解壓這些工具。長片請預留數 GB 給音訊與暫存檔。

| 外部工具 | 用途 | 本次健檢使用的版本 |
|---|---|---|
| [FFmpeg](https://ffmpeg.org/download.html)（`ffmpeg`） | 語音轉錄、快取音訊重轉、直播追錄 | n9.0.2 |
| [Node.js](https://nodejs.org/)（優先找 `node`，其次 `nodejs`） | 配合 yt-dlp 執行 YouTube 播放器腳本 | v24.15.0 |
| [yt-dlp](https://github.com/yt-dlp/yt-dlp#installation)（`yt-dlp`） | 取得影片資訊、YouTube 字幕、音訊和直播來源 | 2026.12.12 |

以上為測試版本。建議使用近期的 Node.js 和支援 `--js-runtimes` 的 yt-dlp，確認安裝包含 YouTube 所需的 EJS 元件。匯入本機 SRT／VTT、查閱與重新分析既有逐字稿都不需要這三項工具。AI 分析仍需連線到 oMLX。

## 2. 首次安裝

用日後執行工作台的帳號安裝。以下命令以新目錄為例，若已有工作台，請先看第 6 節。

```sh
app="$HOME/.local/opt/yt-marker"
mkdir -p "$app"
install -m 0755 ./yt-marker "$app/yt-marker"
cd "$app"
./yt-marker serve
```

### 瀏覽器首次設定

1. 在本機終端機使用啟動時顯示的一次性連結，或開啟 [本機工作台](http://127.0.0.1:8787/) 並貼入設定碼。使用 systemd 時，請在部署主機上以服務帳號讀取資料目錄的 `setup.token`。預設可用 `cat "$HOME/.local/opt/yt-marker/data/setup.token"`。服務重啟後舊設定碼失效。
2. 填寫 oMLX API Endpoint、API Secret 和工作台 `admin` 密碼，確認密碼後按「儲存並啟動工作台」。請勿分享一次性連結或設定碼。遠端設定建議用 SSH 轉發或 HTTPS。
3. 完成後會移除設定碼並啟動佇列。點「前往工作台」，使用 `admin` 和工作台密碼登入，再確認模型清單。首次設定檢查必填欄位與網址格式，實際模型連線在登入後測試。

升級時會沿用已設定的連線或密碼。若已有管理員密碼，進入設定頁前要先登入。設定未完成時，任務、資料與自動化 API 均不開放。

### 預先設定與自動部署

預設資料目錄是執行檔旁的 `data/`。若不使用瀏覽器初始化，可先執行 `./yt-marker init-config` 建立權限 `0600` 的設定檔，填妥 `data/config.json` 的 `endpoint` 和 `secret`，再執行 `./yt-marker set-password`。兩項都已設定時直接啟動工作台。範例的空白金鑰須換成實際值。

```json
{
  "listen": "127.0.0.1",
  "allowedHosts": [],
  "endpoint": "https://omlx.example.com/v1",
  "secret": "",
  "asr": "whisper-large-v3-turbo-asr-fp16",
  "llm": "qwen4",
  "disableVAD": false,
  "retainAudio": 1
}
```

- `listen` 是工作台要監聽的 IP。預設 `127.0.0.1`。供內網使用時可填主機的內網 IP，或填 `0.0.0.0` 監聽所有 IPv4 介面。`::` 只監聽 IPv6。埠號由 `--port` 指定。
- `allowedHosts` 是額外接受的 HTTP 主機名稱或 IP。使用實際連入的主機 IP 時保持 `[]`。使用網域時填入例如 `["marker.home.arpa"]`，省略協定、埠號與路徑。這個清單不限制用戶端來源 IP。
- oMLX 在另一台電腦時，請填那台電腦的可達位址。若省略結尾的 `/v1`，程式會自動補上。
- `secret` 只填金鑰本身，無需 `Bearer` 前綴。此欄必填。跨網路連線請用 HTTPS 或受保護的通道。
- `asr` 和 `llm` 填入實際模型 ID。可先啟動工作台，從「模型清單」取得機器上可用的名稱，再指定預設值。
- `disableVAD` 為 `false` 表示啟用語音活動偵測。`retainAudio` 預設保留最新 1 筆音訊，另行固定的音訊不計入。
- 首次設定完成後，修改連線設定須重新啟動。既有的 `base`、`key` 仍可使用。金鑰以明文保存在本機，請勿將設定檔、資料庫或備份隨程式轉交。

## 3. 啟動與驗收

用 `./yt-marker --help` 查看所有指令，`./yt-marker serve --help` 查看啟動參數。舊版腳本仍可直接執行 `./yt-marker`，或使用 `-init-config`、`-set-password`、`-check-tools` 與原本的單橫線參數。

可在啟動前以服務帳號執行 `./yt-marker check-tools`。這個指令只讀取路徑和版本，不建立資料目錄。全部通過時結束碼為 0，有缺漏或無法執行時為 1。缺少工具仍能啟動工作台。

### 讓其他電腦連線

完成設定並停止前景服務後，在部署主機上以服務帳號執行。若使用自訂資料目錄，請帶相同的 `--data`。

```sh
cd "$HOME/.local/opt/yt-marker"
./yt-marker serve --listen 0.0.0.0 --port 8787
```

1. 假設部署主機的內網 IP 是 `192.168.1.30`，瀏覽器開啟 `http://192.168.1.30:8787/`，以固定帳號 `admin` 和剛設定的密碼登入。所有連入者共用任務與資料，也能修改或刪除紀錄。
2. `--listen` 只覆蓋這次啟動。若希望重啟後沿用，將 `data/config.json` 裡的 `listen` 改成部署主機的內網 IP 或 `0.0.0.0`。之後直接執行 `./yt-marker`，下方 systemd 範例也會沿用設定。

**傳輸安全**　[HTTP Basic 驗證](https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Authentication)本身沒有加密。請限制來源，跨網路使用時透過 VPN 或 HTTPS 反向代理，避免直接將 HTTP 連接埠開放到公網。若代理與服務同機，可保留 `127.0.0.1`，在 `allowedHosts` 填入代理保留的對外網域，將整個站點轉發到 `http://127.0.0.1:8787`，並保留 `Host` 和 `Authorization` 標頭。

### 密碼管理與本機模式

- 在 `/login` 輸入工作台管理員密碼，帳號固定為 `admin`。瀏覽器須允許本站 Cookie。登入狀態保留 12 小時，可用右上角的「登出」提前結束。服務重啟後須重新登入。自動化 API 仍接受 HTTP Basic 帳密。

- 工作台只在資料目錄的 `web-password.bcrypt` 儲存密碼雜湊，權限為 `0600`。此檔和 oMLX 的 `secret` 分開。重設密碼時再次執行 `set-password`，再重啟服務。重啟後請重新登入。
- 工作台資料、任務 API 和下載（含本機）都需要驗證。工作台密碼不可空白，最多 72 個 UTF-8 位元組。自動部署可用 `./yt-marker set-password < /安全路徑/密碼檔` 讀取單行密碼，請勿將密碼寫在指令參數裡。
- 若只在本機使用，可沿用預設設定執行 `./yt-marker` 並開啟 [本機工作台](http://127.0.0.1:8787/)。舊版未設定密碼的部署會先進入首次設定。也可以在另一台電腦使用 `ssh -N -L 8787:127.0.0.1:8787 USER@SERVER` 轉發後開啟同一網址。

### 功能驗收

點右上角「環境健檢」，查看服務實際使用的路徑、版本和錯誤提示。安裝到原有路徑後，按「重新檢查」即可。若修改服務的 `PATH`，需重啟服務。健檢會執行工具的版本指令並檢查 yt-dlp 是否接受 `--js-runtimes`，不會驗證 YouTube 存取、EJS 或模型連線。

用另一個終端機檢查服務。curl 會提示輸入工作台密碼。若只監聽特定 IP，請替換下面的 `127.0.0.1`。

```sh
curl -fsS -u admin http://127.0.0.1:8787/api/config
curl -fsS -u admin http://127.0.0.1:8787/api/models
```

第一項的 `configured` 為 `true` 表示有設定端點。第二項成功列出預期模型，才表示連線與模型掃描成功。也可在網頁按「模型清單 → 重新掃描模型」。最後用一部短片建立任務，確認轉錄完成、逐字稿可開啟，並能看到分析結果。

要變更路徑或埠號，可用 `--data /path/to/data`、`--config /path/to/config.json`、`--port 8788`。明確指定的設定檔須先建立。變更埠號時，請一併調整驗收網址與 SSH 轉發埠。用同一個資料目錄時只允許啟動一個服務。

### 用 API 自動提交存檔並下載 HTML

先在伺服器設定 oMLX 的 `endpoint`、`asr` 和 `llm`，在工作台選好預設分析設定檔。任務會保存送出當下的設定。HTTP Basic 帳密與工作台相同。請勿把 oMLX Secret 當成工作台密碼。可從 `GET /api/openapi.json` 取得自動化介面的 OpenAPI 定義。

| 操作 | 請求 | 結果 |
| --- | --- | --- |
| 提交 | `POST /api/tasks` | 以 JSON 傳入 `url`，另加 `X-YT-Marker: 1`。成功回傳 HTTP 202，`Location` 和 `statusUrl` 都指向狀態查詢網址 |
| 查詢 | `GET /api/tasks/{id}` | 回傳 `taskId`、`analysisId`、`phase`、`state`、`stage`、`progress`、`eventCount`。完成且有事件時帶有 `htmlUrl` |
| 下載 | `GET /api/tasks/{id}/guide.html` | 下載含時間連結、樣式與互動搜尋的 HTML。尚未完成回傳 409，查無任務或沒有事件回傳 404 |

只需提供公開 YouTube 影片或直播存檔的網址。可選填 `mode`，預設 `auto` 先找中文字幕，找不到時轉錄音訊。`audio` 強制語音轉錄，`subs` 只用字幕。正在直播的場次請從工作台追錄。

以下 Bash 範例用 curl 和 jq，每 10 秒查詢一次。請將環境變數 `YT_MARKER_NETRC` 指向只有自己可讀的 curl netrc 帳密檔。該檔以 `machine 主機名 login admin password 工作台密碼` 設定。遠端連線請用 HTTPS 或受保護的通道。

```bash
set -euo pipefail
base=${YT_MARKER_URL:-http://127.0.0.1:8787}
base=${base%/}
args=(--fail-with-body --silent --show-error --netrc-file "${YT_MARKER_NETRC:?請設定 netrc 檔案路徑}")
video=${VIDEO_URL:-https://www.youtube.com/watch?v=-wa8_dDewpY}
request=$(jq -nc --arg url "$video" '{url:$url}')
task=$(curl "${args[@]}" -H 'Content-Type: application/json' -H 'X-YT-Marker: 1' \
  --data "$request" "$base/api/tasks")
id=$(jq -er '.taskId' <<<"$task")
status_url=$(jq -er '.statusUrl' <<<"$task")
echo "Task $id  $base$status_url"
while true; do
  jq -r '"\(.phase)  \(.progress)%  \(.stage)"' <<<"$task"
  case $(jq -er '.state' <<<"$task") in
    done) break ;;
    failed|cancelled) exit 1 ;;
  esac
  sleep 10
  task=$(curl "${args[@]}" "$base$status_url")
done
html_url=$(jq -r '.htmlUrl // empty' <<<"$task")
if [[ -n $html_url ]]; then
  curl "${args[@]}" "$base$html_url" -o "task-$id.html"
  echo "已下載 task-$id.html"
else
  echo "分析完成，沒有可匯出的事件。"
fi
```

`progress` 是目前階段的百分比，從 `transcription` 進入 `analysis` 後會重新起算。中斷輪詢時請用原來的 `taskId` 繼續查詢。重複 POST 會建立新任務。服務重啟後 ID 仍有效。重判、對話修訂或更換定稿都不會改變這個任務指向的首次分析。刪除來源任務會移除此 ID，刪除首次分析則會顯示失敗。

## 4. 選用 systemd 背景執行

如果希望登入後自動執行，先等測試任務結束，再於前景程式按 Ctrl+C。將下列內容儲存為 `~/.config/systemd/user/yt-marker.service`。若目錄不存在，先執行 `mkdir -p ~/.config/systemd/user`。

```ini
[Unit]
Description=YT Marker

[Service]
Type=simple
Environment="PATH=%h/.local/bin:/usr/local/bin:/usr/bin:/bin"
WorkingDirectory=%h/.local/opt/yt-marker
ExecStart=%h/.local/opt/yt-marker/yt-marker serve
Restart=on-failure
RestartSec=5
UMask=0077

[Install]
WantedBy=default.target
```

```sh
systemctl --user daemon-reload
systemctl --user enable --now yt-marker.service
systemctl --user status yt-marker.service
journalctl --user -u yt-marker.service -n 50 --no-pager
```

若工具由 mise 或 nvm 管理，請把執行檔所在的目錄加入上方 `Environment` 的 `PATH`。systemd 的環境可能和登入終端機不同。修改服務檔後請先執行 `systemctl --user daemon-reload`。

以上使用 systemd 使用者服務。若要在未登入或登出後繼續追錄，請由管理者確認目標主機已為該帳號開啟 lingering。修改設定後，等工作與直播結束再執行 `systemctl --user restart yt-marker.service`。

## 5. 排查常見問題

| 現象 | 處理方式 |
|---|---|
| 網頁打不開 | 確認監聽 IP、埠號、服務狀態及防火牆。從別台電腦連入請使用主機實際 IP。 |
| 看到 401 或 403 | 401 時檢查 admin 密碼與代理轉發的 Authorization。403 時檢查網域是否已加入 allowedHosts，API 寫入還需要 X-YT-Marker 標頭值 1。 |
| 掃描不到模型 | 在工作台主機確認 oMLX 可達，核對 `endpoint`、`secret` 及模型是否已安裝。修改設定後重啟。 |
| 提示資料目錄正在使用 | 查明是否已用 systemd 或另一個終端機啟動同一份工作台。 |
| YouTube 處理失敗 | 先看「環境健檢」的版本及路徑，檢查 yt-dlp 與 EJS、影片公開狀態、網路及可用磁碟空間。 |

## 6. 更新與回滾

**本版首次使用 `marker.sqlite`，工作台會從空白開始。** 可以保留 `config.json` 和 `web-password.bcrypt`。程式會略過舊的 `tasks.sqlite`、`job-*/`、`audio/` 與 `bin/`，不會匯入歷史任務、逐字稿、事件、對話或自訂分析設定檔。若希望節省磁碟空間，可以另建資料目錄，只帶入設定和密碼檔。

新版的 `marker.sqlite` 保存佇列、版本、事件和關聯，逐字稿內容在 `transcripts/`，續跑資料在 `work/`，音訊快取在 `recordings/`。**還原時請在啟動前一次放回同一份備份中的資料庫和這三個目錄**，服務啟動會清理未被引用的工作檔與逐字稿。資料庫結構更新已內嵌於執行檔。

請先安裝外部工具，用新版的 `check-tools` 驗證。

1. 檢查工作總覽，等轉錄、判讀、直播與等待復播都結束。停止服務。若採用上面的 systemd 設定，執行 `systemctl --user stop yt-marker.service`。
2. 將目前的 `yt-marker` 和完整 `data/` 備份至僅管理者可讀的另一個目錄。自訂的外部設定檔也要備份。
3. 在另一個目錄驗證新檔的 SHA-256，再用 `install -m 0755 ./yt-marker "$HOME/.local/opt/yt-marker/yt-marker"` 替換程式。保留原資料與設定。
4. 重新啟動服務，核對模型與工作台。首次切換時可匯入一小段字幕測試，之後更新可核對原有的任務數、逐字稿和事件。若採用 systemd，執行 `systemctl --user start yt-marker.service`。
5. 若需回滾，先停機並另存更新後資料，再恢復同一備份時間點的程式和資料目錄，重新啟動並核對。避免覆蓋更新後新增的紀錄。
