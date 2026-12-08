# アーキテクチャ設計

swarm-viewer の全体構成・技術選定・レイヤー構造・通信フローを定める。要件は[機能要件](../requirements/functional.md)・[非機能要件](../requirements/non-functional.md)、保存データは[ER / データモデル](er.md)、画面ルートと外部 API の形は [API 仕様](../api/endpoints.md)、モジュール分割は[コンポーネント設計](../components/overview.md)を参照する。

> §1〜§10 はデスクトップ版（Wails）の構成。Android 版（Kotlin + Jetpack Compose）の構成は [§12](#12-android-版の構成)、固有の設計（WorkManager・通知・権限・レイアウト・テストベクタ）は [Android 版の設計](../android/overview.md)を参照する。§11 の未確認事項は両方を含む。

## 1. 設計方針

フロントエンドは **HALT（HTMX + Atomic Design + Lit + Templ）** に従う。バックエンドファースト・SPA を作らない・状態はサーバー（Go）が持つ。

| 方針 | viewer での適用 |
|------|----------------|
| サーバーがUI制御を握る | 画面は Go（Gin + Templ）が HTML で返し、HTMX が差し替える。クライアント JS は HTMX 本体と、可視性制御・トースト消去の数行（`app.js`）、グローバルのエラーリスナーのみ |
| HATEOAS | 利用可能なアクションだけを HTML に含める。見るだけの接続には操作系のコントロール（選択肢のボタン・送信欄・中断・終了・「＋ 始める」）を HTML に含めない。操作の接続でも、ペインの状態（`working`・`asking` など）で出せる操作だけを出す |
| 「サーバー」はアプリ内 | HTTP は Wails のアセットハンドラ（`http.Handler`）経由で WebView と Go が話す。**TCP ポートは開かない**（token を WebView の JS に渡さない NFR-SEC-3 と、外部プロセスからの到達を避けるため） |
| 疎結合 | swarm-console との通信（MCP）・SQLite・OS 秘密領域・OS 通知は、それぞれ interface の裏に置いて差し替え可能にする |
| 接続の種類ごとの許可リスト | swarm-console への呼び出しは、接続の種類（URL の path。見るだけ = `/report`、操作 = `/ops`）ごとの許可リストのツールだけ。見るだけの接続は `/ops` を呼ぶコードパスを通らない（NFR-SEC-1・NFR-SEC-14） |

## 2. 技術スタック

| レイヤー | 技術 | 役割・選定理由 |
|---------|------|---------------|
| デスクトップシェル | Wails v3（v3.0.0 以降） | Win/Mac ネイティブ。アセットハンドラに `http.Handler` を渡せる。カスタム URL スキーム・シングルインスタンス・システムトレイ・ネイティブ通知を提供する |
| サーバーフレームワーク | Go + Gin | ルーティング + SSR（`*gin.Engine` は `http.Handler`。Wails のアセットハンドラへそのまま渡す） |
| API フレームワーク | Huma | OpenAPI 3.1 自動生成。HALT 標準に従って組み込む。v1 は公開する JSON オペレーションを持たない（§4.3） |
| テンプレートエンジン | Templ | 型安全な Go HTML テンプレート |
| インタラクション | HTMX（+ `response-targets` 拡張） | サーバー駆動の DOM 更新、ポーリング |
| リッチ UI | Lit | **初版は使わない**（使用基準に該当する画面がない）。導入時の規約は §8 |
| スタイリング | Tailwind CSS | ユーティリティクラス。ダークモードは CSS カスタム変数 + Tailwind |
| MCP クライアント | 公式 Go SDK（`github.com/modelcontextprotocol/go-sdk/mcp`） | swarm-console `/report`・`/ops` へ `tools/call`。HTTP トランスポートに独自の `http.Client` を渡し、Bearer 付与とタイムアウトを制御する |
| 内部 DB | SQLite（`modernc.org/sqlite`、CGO 不要） | 接続・設定・直近スナップショット・通知済み記録（NFR-DAT-1・2。[ER](er.md)） |
| 秘密領域 | OS キーストア（macOS Keychain / Windows Credential Manager）を `github.com/zalando/go-keyring` 経由で利用 | token の保存（NFR-SEC-2）。ライブラリ選定の理由は[コンポーネント設計 §1](../components/overview.md) |
| ビルド | `wails3 build` + Tailwind CLI | HTMX は `node_modules` から配置。esbuild は Lit 導入時に追加する |

> **Wails v3 について**: 公式ドキュメント（2026-11-03 時点）は v3.0.0 をリリース済みとして記載している。API 差異が大きい領域（トレイ・通知・URL スキーム）は §11 の未確認項目に挙げ、実機で確認してから確定する。

## 3. 全体構成

```mermaid
graph TD
    subgraph Desktop[デスクトップ端末（Win/Mac）]
        subgraph App[swarm-viewer 単一プロセス（Wails v3）]
            WV[WebView<br/>HTML + HTMX + Tailwind]
            Asset[アセットハンドラ<br/>Gin Engine + Templ + Huma]
            Svc[service 層<br/>Pairing / Connection / Snapshot / Notification / Settings]
            Repo[repository 層]
            Sched[通知スケジューラ<br/>（goroutine）]
            Upd[新しい版の確認・更新<br/>service/updater（goroutine）]
            Tray[システムトレイ / 単一インスタンス / URL スキーム受信]
        end
        SQLite[(SQLite<br/>接続・設定・スナップショット・通知済み記録)]
        Keystore[(OS 秘密領域<br/>token)]
        OSN[OS 通知]
    end
    Console[swarm-console<br/>tailnet IP:48120 /report・/ops]
    GH[GitHub Releases<br/>api.github.com・Releases の配信元]

    WV <-->|in-process HTTP<br/>HTML フラグメント| Asset
    Asset --> Svc
    Tray --> Svc
    Sched --> Svc
    Svc --> Repo
    Repo --> SQLite
    Repo --> Keystore
    Repo -->|MCP tools/call<br/>Bearer: report / ops トークン| Console
    Upd -->|https のみ・別クライアント<br/>token・認証ヘッダーなし| GH
    Upd -->|検証済みの更新ファイル| OSI[OS のインストーラ / .app の差し替え]
    Asset --> Upd
    Svc --> OSN
    OSN -.クリック.-> Tray
```

## 4. レイヤー構造

### 4.1 ディレクトリ構成

HALT のレイヤード構成に、デスクトップシェルの `app/` を加える。

```
swarm-viewer/
├── main.go                      # エントリーポイント（Wails アプリ生成・配線のみ）
├── build/config.yml             # Wails ビルド設定（URL スキーム swarm-viewer を宣言）
├── internal/
│   ├── buildinfo/               # アプリ自身の版（`Version`。リポジトリでは "dev"。リリースのビルドだけ set-version.sh が書き換える。Issue #109）
│   ├── domain/                  # ドメインモデル・純粋ロジック（他層に依存しない）
│   │   ├── ops/                 #   操作モードのツール結果・入力の検査・失敗の分類（`PaneTail`・`AskCard`・`Pick`・`StartRequest`・`Failure` ほか。linterly の 1 ディレクトリ 2,000 行の上限のためサブパッケージ）
│   │   ├── update/              #   新しい版の確認の純粋ロジック（版の比較 `Parse`・`Newer`、Release JSON `ParseRelease`、`SHA256SUMS` `ParseSums`、アセット名 `AssetName`、許可ホスト `CheckURL`・`AllowedHosts`。ネットワーク・OS に触れない。Issue #109）
│   │   ├── report.go            #   Report / Pane / PaneState / Usage / Host / Attention / Warning
│   │   ├── connection.go        #   Connection / ConnectionKind（URL の path から導く）/ PairingPayload / URL 検証（NFR-SEC-4・5）
│   │   ├── notify.go            #   状態遷移の検知・通知対象判定（純粋関数）
│   │   └── settings.go          #   Settings とその許容値
│   ├── repository/              # データアクセス層（domain のみに依存）
│   │   ├── report/              #   swarm-console /report・/ops への MCP クライアント（種類別の許可リスト）
│   │   ├── store/               #   SQLite（マイグレーション付き）
│   │   ├── secret/              #   OS 秘密領域
│   │   ├── release/             #   GitHub Releases の取得（最新リリースの確認・アセットのダウンロード）。swarm-console 用（`report/`）とは別の `http.Client`（許可ホスト・https のみ・リダイレクト再検査・資格情報の除去・プライベート／tailnet アドレスの拒否・サイズ上限・途中切れの検出）。`dev.go` は `devupdate` タグ付きビルドだけ（ローカルの偽サーバー用）
│   │   └── installer/           #   更新ファイルの適用。Windows は NSIS インストーラの起動（`ShellExecute`）、macOS は zip の安全な展開・`.app` の差し替え・開き直しの補助プロセス、それ以外は `ErrUnsupported`
│   ├── service/                 # アプリケーションサービス層
│   │   ├── pairing.go
│   │   ├── connection.go
│   │   ├── snapshot.go          #   report 取得・single-flight・直近値キャッシュ
│   │   ├── updater/             #   `updater.Service`（別パッケージ）: 起動時と 6 時間ごとの確認・「自動で確認する」の購読・更新（取得 → SHA-256 の検証 → 適用 → 終了）・失敗の種類（`FailKind`）。`Source`・`Installer` は interface で、テストは偽物に差し替える
│   │   ├── notification.go      #   通知スケジューラ・遷移検知・重複抑止
│   │   ├── paneservice/         #   PaneService（別パッケージ。linterly の 1 ディレクトリ 2,000 行の上限のため）: ペイン詳細・質問・送信・中断・起動・終了（種類の確認・排他・ログ）。`paneservice.Client` が repository/report の操作メソッドを受ける interface
│   │   └── settings.go
│   ├── app/                     # Wails シェル（service を呼ぶ・UI 層ではない）
│   │   ├── window.go            #   メインウィンドウ・SetURL による遷移（Navigator 実装）
│   │   ├── tray.go              #   トレイ常駐・メニュー
│   │   ├── protocol.go          #   swarm-viewer:// の受信
│   │   ├── notifier.go          #   OS 通知（service が使う interface の実装）
│   │   ├── shell.go             #   Wails アプリの生成・単一インスタンス・終了処理
│   │   ├── applog/              #   ログのマスク・ローテーション設定（Wails 非依存）
│   │   ├── compose/             #   SQLite・service・router の組み立てと recovery モードの切替（Wails 非依存）。`update.go` が `updater.Service` を組み立てる（`Version`・`Quit` は main.go が渡す）
│   │   ├── deeplink/            #   swarm-viewer:// の抽出・下書き作成・遷移（Wails 非依存）
│   │   ├── idgen/               #   IDGenerator（ULID）の実装
│   │   ├── navpath/             #   遷移先パスの検証
│   │   ├── notice/              #   OS 通知の中身の組み立てとクリック時の遷移先
│   │   ├── swap/                #   差し替え可能な http.Handler（アセットハンドラ用）
│   │   └── theme/               #   デスクトップのウィンドウが使う色の定数（`Bone`。`static/src/css/app.css` の `--bone` と同じ値。Wails 非依存。NFR-DSG-2）
│   ├── router/                  # Gin ルーティング定義（画面ルート + Huma の登録）
│   └── web/                     # Web 層
│       ├── handler/             #   画面ハンドラ（機能ドメイン別）
│       │   ├── main.go          #     メイン画面・ペイン領域
│       │   ├── connection.go    #     接続の一覧・削除
│       │   ├── pairing.go       #     ペアリング（貼り付け・下書き・確定）
│       │   └── settings.go
│       ├── panehandler/         #   ペイン詳細・操作の画面ハンドラ（別パッケージ。linterly の 1 ディレクトリ 2,000 行の上限のため）
│       │   ├── panehandler.go   #     PaneHandler・ルート登録・対象の解決・見るだけの接続への操作は 403
│       │   ├── live.go          #     ペイン詳細（`P`）・本文の部分描画（`P/live`）
│       │   ├── actions.go       #     質問への回答・送信・中断・終了（`P/pick`・`P/send`・`P/escape`・`P/close`）
│       │   └── start.go         #     新しいセッション（`P/start`・`P/start/dirs`・`P/start/skills`）
│       ├── updatehandler/       #   新しい版の通知と更新の画面ハンドラ（別パッケージ。linterly の 1 ディレクトリ 2,000 行の上限のため）: `GET /update/notice`・`POST /update/apply`。service/updater と domain にだけ依存
│       ├── middleware/          #   CSRF・NoStore・CSP・Recover・RequestLog
│       ├── format/              #   固定文言・表示ラベル・トーン・時刻の整形（presentation。domain は意味だけを持つ）
│       ├── paths/               #   画面ルートと静的アセットのパスの組み立て（`router`・`handler`・templ・`app/deeplink`・`app/notice` が同じ文字列を共有する）
│       ├── atoms/               #   alert / badge / checkbox / empty_state / form（Button・Input ほか）/ icon / modal（ConfirmDialog・ModalHeader）/ nav_link（`#main` を差し替えるアプリ内リンク `NavLink`）/ progress / spinner / toast。部品の一覧は[コンポーネント設計 §6.3](../components/overview.md)
│       ├── molecules/           #   pane_card / usage_row / host_row / session_tab / attention_item / pane_tail / pane_header / kind_badge
│       ├── organisms/           #   session_tabs / pane_grid / usage_panel / host_panel / attention_bar / connection_list / update_notice、`panedetail/`（ペイン詳細の本文: `Live`・`AskCard`・`SendForm`・`StartForm`・`StartConfirm`・`DirPicker`・`SkillPicker`・`StartTaskResult`）
│       ├── pages/               #   main / connections / pairing / settings / pane（`PaneDetailPage`・`PaneStartPage`）
│       ├── layout/              #   base（head・htmx・CSP meta・CSRF meta）
│       └── webtest/             #   コンポーネントテスト用の共通ヘルパー（テストコードからだけ使う）
└── static/
    ├── src/css/app.css          # Tailwind エントリ（`fonts.css`・`motion.css`・`scrollbar.css`・`surface.css` を import。linterly の 1 ファイル 300 行の上限のための分割）
    ├── src/css/fonts.css        # `@font-face`
    ├── src/css/motion.css       # モーションのトークン・アニメーション
    ├── src/css/surface.css      # ダークの地（光・フェード・粒）と面の三段（ガラス・ソフトガラス・不透明）。粒は `src/img/grain.svg`
    ├── src/fonts/               # Sora・Noto Sans JP・JetBrains Mono・Symbols Nerd Font Mono（woff2）と各ライセンス原文（OFL・MIT。コミットする）
    └── dist/                    # ビルド成果物（go:embed 対象）
        ├── js/htmx.min.js
        ├── js/app.js            # 可視性制御（非表示中のポーリング停止・復帰時の即時取得）・トーストの 3 秒消去・アラートのフェード・ボタンのリップル
        ├── js/modal.js          # 確認ダイアログ（hx-confirm）とモーダルの開閉
        ├── css/app.css
        └── fonts/*.woff2        # 同梱フォント（上記 4 書体・6 ファイル）
```

### 4.2 依存ルール

依存は上から下への一方向のみ。逆方向の import は禁止する。

```
handler → service → repository → domain
   ↓            ↑
 Templ       app（Wails シェル）は service を呼ぶ／service が定義した interface を実装する
```

- `domain/`: 他層に依存しない。Report の型、状態遷移の検知（`(前回の状態, 今回の状態) → 通知対象か`）、URL 検証などの純粋なロジック。`domain/update` は新しい版の確認の純粋ロジックだけ（`domain/ops` と同じくサブパッケージ）
- `repository/`: `domain/` のみに依存。MCP・SQLite・キーストア・GitHub Releases・OS のインストーラという外部とのやり取りを、それぞれ domain の型で返す。GitHub Releases の取得（`release/`）は swarm-console 用（`report/`）とは別のクライアントで、互いに import しない
- `service/`: `domain/`・`repository/` に依存。ユースケースを実装する。OS 通知など Wails 依存の機能は **service 側に interface を定義**し、`app/` が実装する（service が Wails を import しない）。`service/updater` は、取得（`Source`）・適用（`Installer`）・設定（`SettingsReader`）を interface で受け取り、アプリの終了（`Quit`）も関数として受け取る
- `web/handler/`・`web/panehandler/`・`web/updatehandler/`: `service/`（`paneservice`・`updater` を含む）・`domain/`（`domain/ops`・`domain/update` を含む）に依存。**`repository/` を直接使わない**（`.golangci.yml` の depguard の規則 `web-handler` が `internal/web/handler/`・`internal/web/panehandler/`・`internal/web/updatehandler/` の 3 つに掛かる）
- `app/`: Wails 依存。`service/` を呼び、`service/` が要求する interface（通知・ウィンドウ遷移）を実装する。`web/` には依存しない（例外は `web/paths`。標準ライブラリだけに依存する小さなパッケージで、`app/deeplink`・`app/notice` が画面ルートのパスを組み立てるために参照する）
- `router/`: `handler/`・`panehandler/` を参照してルートを定義する（`updatehandler/` のルートは `handler.Register` が登録する）
- `buildinfo/`: 何にも依存しない。`main.go` が `buildinfo.Version` を `compose` へ渡す

### 4.3 Huma の位置付け

HALT 標準に従い Gin に Huma を載せ、`/api/v1/openapi.json` を公開する構成にする。ただし:

- v1 は Lit を使わず、JSON を必要とするクライアントがいないため、**登録する JSON オペレーションは持たない**（OpenAPI スペックは空の paths になる）
- Huma は「Lit アイランドを足すときに `/api/v1/...` を生やす土台」を用意しておく目的で入れている。未使用の依存が残るコストは実装 Issue のレビューで再確認する（受け入れ条件に明記）
- 画面と同じデータソースを使う原則（Output の `Body` に domain モデルを使う）は、オペレーション追加時に守る

## 5. 通信フロー

### 5.1 起動とメイン画面表示

```mermaid
sequenceDiagram
    participant OS
    participant App as Wails アプリ（main.go）
    participant WV as WebView
    participant H as Gin ハンドラ
    participant S as service
    participant C as swarm-console

    OS->>App: 起動
    App->>App: SQLite を開く・マイグレーション
    App->>App: 単一インスタンスのロック取得
    App->>App: トレイ登録・通知スケジューラ開始
    App->>WV: ウィンドウ作成（URL = /）
    WV->>H: GET /
    H->>S: 接続一覧・直近の選択
    alt 接続が 0 件
        H-->>WV: 200 ペアリング画面（リダイレクトしない）
    else 接続あり
        H-->>WV: 200 フルページ（レイアウト + 上段タブ（直近のタブ、無ければ 1 件）+ 保存済みの直前値をグレーアウトしたペイン領域）。ホストとは通信しない
    end
    WV->>H: GET /connections/{cid}/sessions/{sid}/snapshot（hx-trigger="load"）
    H->>S: Snapshot(cid, sid) と Tabs(cid)（古いとき。短い上限付き）
    S->>C: tools/call report {format:json, session} / sessions_list
    C-->>S: report JSON / セッション一覧
    S-->>H: Snapshot・タブ（domain）
    H-->>WV: フラグメント（要対応バー + ペイングリッド + 利用上限 + ホスト負荷）+ #session-tabs の OOB
```

### 5.2 画面更新ポーリング（HTMX）

スナップショット領域は HTMX が自分自身を再取得する。

```html
<div id="snapshot"
     hx-get="/connections/c1/sessions/0/snapshot"
     hx-trigger="load, every 10s, refresh from:body"
     hx-swap="innerHTML">
</div>
```

- 間隔（`10s` の部分）は設定（`screen_poll_seconds`）に従い、**サーバーが属性値をレンダリングする**（クライアントは値をハードコードしない）
- 非表示・最小化中の停止と、復帰時の即時取得は、同梱の静的 `app.js` が行う（`document.hidden` の間は `htmx:beforeRequest` で `…/snapshot` を取り消し、`visibilitychange` で `refresh` を発火。NFR-AVL-4・FR-POLL-3）。トリガーフィルタ式 `[document.visibilityState === …]` は使わない: htmx が eval で評価するが、CSP は `unsafe-eval` を許さないため
- 「更新」ボタンは `hx-get` で同じ URL を明示的に取得する（FR-POLL-2）
- 前のリクエストが終わる前に次を出さないため `hx-sync="this:drop"` を付ける（NFR-PERF-5）。サーバー側も同一 `(接続, セッション)` の取得を single-flight にし、重複リクエストが重なっても swarm-console へ出す `report` は 1 本にする
- 失敗時はこれまでの表示を残したまま失敗状態のバナー OOB を返す（FR-ERR-1）。HTTP ステータスはアプリ内の通信なので 200 のまま返し、状態は HTML で表現する

### 5.3 セッション・接続の切り替え

- **セッションタブ**: 各タブは `hx-get="/connections/{cid}/sessions/{sid}"` + `hx-target="#main"` + `hx-push-url` なし。クリックで main 領域（タブ + スナップショット）を差し替える。差し替え時にサーバーが `last_session` を SQLite へ記録する（FR-SESS-3）
- **接続切り替え**: 接続セレクタから `/connections/{cid}` へ遷移し、サーバーがその接続の `last_session`（なければ先頭の許可セッション）のメイン画面をその場に返す（WebKit の WebView が 3xx を扱えないため、リダイレクトしない。§11 #7）
- 切り替え後の最初の取得は、対象セッションの `report` のみ（他セッションは取得しない）

### 5.4 ペアリング

```mermaid
sequenceDiagram
    participant Host as ホスト（swarm-console pair。report か ops）
    participant OS
    participant P as app/protocol.go
    participant S as PairingService
    participant WV as WebView
    participant C as swarm-console
    participant K as OS 秘密領域
    participant DB as SQLite

    Host-->>OS: swarm-viewer://pair?v=1&url=...&token=...
    OS->>P: URL 受信（起動中は単一インスタンス経由で転送）
    P->>S: Parse(url)（v・url の検証 NFR-SEC-4・5）
    S->>S: 下書きをメモリに保持（不透明 ID・TTL 5 分）
    P->>WV: SetURL(/pairing/drafts/{draftID})
    WV->>S: GET /pairing/drafts/{draftID}（token は画面に出さない）
    Note over WV,S: 貼り付けの場合は POST /pairing（テキストを 1 回だけ送る）
    WV->>S: POST /pairing/drafts/{draftID}/confirm
    S->>C: tools/call sessions_list（疎通確認 FR-PAIR-2）
    alt 成功
        S->>K: token を保存
        S->>DB: connections / settings を保存
        S-->>WV: メイン画面へ（HX-Redirect）
    else 失敗
        S-->>WV: エラーフラグメント（保存しない）
    end
```

- ディープリンクで受けた token は **WebView に渡さない**。下書き ID だけを URL に載せる。貼り付けは入力テキストを一度だけ POST し、サーバーは解析後に即座に破棄する（NFR-SEC-7）
- 再ペア（同じ `url`）は新規追加でなく token の差し替えにする（[機能要件 §4.2](../requirements/functional.md)）

### 5.5 通知スケジューラ

```mermaid
sequenceDiagram
    participant T as Scheduler（goroutine）
    participant N as NotificationService
    participant C as swarm-console
    participant DB as SQLite
    participant OS as OS 通知

    loop 通知用ポーリング間隔（既定 10 分）または画面更新で取得されたスナップショット
        T->>N: Tick
        N->>DB: 全接続を取得
        loop 接続 × 許可セッション（順次）
            N->>C: tools/call sessions_list / report
            alt 取得成功
                N->>DB: 通知済み記録と突き合わせ
                N->>N: domain.Detect(前回の記録, 今回の panes)
                opt 新たな asking / stalled への遷移
                    N->>OS: 通知（接続名・セッション・pos・状態）
                    N->>DB: 通知済みとして記録
                end
                N->>DB: 状態を抜けたペインの記録を削除
            else 取得失敗
                N->>N: 飛ばして次へ（記録は変更しない）
            end
        end
    end
```

- 画面更新（選択中セッション）で取得した結果も同じ `Detect` に流す。ペインの同一性は `id`（tmux ペイン ID）、記録のキーは `(接続, セッション, ペイン ID, 状態)`
- 通知がオフの間は取得しない（[機能要件 §8.3](../requirements/functional.md)）
- 接続の新規ペアリング後、全許可セッションの一巡（`connections.baselined_at` が埋まるまで）は、通知せず現在の状態の記録だけを行う
- 通知のクリックは `app/notifier.go` がウィンドウを前面に出し、`SetURL(/connections/{cid}/sessions/{sid})` で該当タブへ遷移する

### 5.6 ペイン詳細と操作（操作モード）

```mermaid
sequenceDiagram
    participant WV as WebView
    participant H as Gin ハンドラ（web/panehandler）
    participant S as PaneService / SnapshotService
    participant C as swarm-console

    WV->>H: GET /connections/{cid}/sessions/{sid}/panes/{pos}（見るだけも可）
    H-->>WV: ヘッダ + 本文領域（hx-get=…/live, hx-trigger="load, every 5s, refresh from:body"）
    loop 開いている間だけ 5 秒ごと / 更新ボタン
        WV->>H: GET …/panes/{pos}/live?lines=30
        H->>S: report（single-flight）で状態を取り直す
        S->>C: tools/call report {format:json, session}
        H->>S: pane_tail
        S->>C: tools/call pane_tail {session, pane, lines}
        opt 状態が asking
            H->>S: ask_card
            S->>C: tools/call ask_card {session, pane}
        end
        H-->>WV: フラグメント（状態ヘッダ・質問カード・pane_tail。操作の接続は送信欄・中断・終了も）
    end
    Note over WV,C: 以下は操作の接続（/ops）のみ。見るだけの接続は 403 で、コンソールには通信しない
    WV->>H: POST …/pick {n}（押したらすぐ。確認なし）
    H->>S: 種類の確認 → 同じペインの排他 → ask_pick
    S->>C: tools/call ask_pick {session, pane, n}（POST /ops）
    C-->>S: {ok, card_closed, …}
    H-->>WV: 質問カードのフラグメント + トースト OOB
    WV->>H: POST …/escape（確認ダイアログで確定したフォームだけ。confirm=true）
    H->>S: 種類の確認 → 排他 → send_escape {confirm: true}
    S->>C: tools/call send_escape
```

- 呼び出しの順序は常に「接続の種類の確認 → 同じ `(接続, ペイン)` の排他 → ツール呼び出し」。見るだけの接続、または実行中の操作がある場合は、**通信せず**に断る（`ErrOpsRequired` 相当・「前の操作がまだ終わっていません」）。排他は service が持つ（ハンドラ・UI の無効化と二重）
- ペイン詳細の本文の自動更新は、確認ダイアログが開いている間は止まる（`app.js` が `dialog[data-modal][open]` の間、`…/live` へのリクエストを取り消す）。操作のボタン・送信は `hx-sync="#pane-live:replace"` で、進行中の自動更新より先に送る。「その他（自分で書く）」と指示の入力欄は `hx-preserve` で、自動更新の再描画で入力途中の文字が消えない
- 中断（`POST P/escape`）・終了（`POST P/close`）は、確認ダイアログを経たフォームだけが付ける `confirm=true` が無ければ `send_escape`・`pane_close` を呼ばない（`confirm_required`）。`POST P/close`・`POST P/start` は、送る前にサーバー側でも最新の `report` のペイン状態を再検査する（`close` は `idle`・`shell` だけ、`start` は `shell` だけ、`start` の `resend=1` は `idle` だけ。合わなければ通信せず `invalid_state`）
- 401・403 は `ConnectionService` の `needs_repair` を立て、その接続のポーリングと操作を止める（[API 仕様 §1.5](../api/endpoints.md)）。操作の結果は固定文言で出し、ホストの `message` を画面に出さない（[機能要件 §10.1](../requirements/functional.md)）
- 新しいセッションは `GET P/start`（入力画面。`shell` のペインだけ）→ `GET P/start/dirs?path=`（`dir_list` を 1 階層ずつ。`pick=1` は選択済みの表示）→ `GET P/start/skills?agent=`（スキルの選択部品。`skill_list`。操作の接続のみ。見るだけは 403 と固定文言。取得結果は画面を開いている間のメモリだけに持つ）→ `POST P/start` の 2 段階（`confirm=1` が無ければ確認画面を返すだけで `pane_start` は呼ばない。`edit=1` で入力画面へ戻る。`confirm=1` で `pane_start`。`agent`・`cwd`・`title` に加えて任意の `skill`・`task`（本文）を受ける）。`pane_start` が `ok: true` で `state` が `idle` のときだけ、同じペインの排他（FR-OPS-9）を保ったまま続けて `send_text` で最初のタスクを送る（`idle` 以外・`pane_start` の失敗なら送らない。`send_text` が失敗でも `pane_close` は呼ばず自動リトライもしない）。送れなかったときは結果の表示を返し、`resend=1`（「もう一度送る」。`skill`・`task` だけを使い `send_text` だけを送る。ペインが `idle` でなければ通信せず `invalid_state`）で送り直す。成功は `HX-Redirect` でペイン詳細へ（トーストは出さない。終了の成功も `HX-Redirect` でメイン画面へ）
- 本文（`pane_tail`・質問文・送信本文）は Templ のエスケープで描画し、`templ.Raw` を使わない。ログには接続 ID・ツール名・種別・コード・ペイン位置だけを出す（NFR-SEC-10・11）

### 5.7 新しい版の確認と更新（Issue #109）

```mermaid
sequenceDiagram
    participant M as main.go / compose
    participant U as service/updater
    participant R as repository/release（GitHub）
    participant WV as WebView
    participant H as web/updatehandler
    participant I as repository/installer

    M->>U: Run（通常モードで準備できたら goroutine で 1 度だけ。版が dev・更新ファイルの無い OS ならすぐ返る）
    U->>R: Latest（起動時と 6 時間ごと。自動で確認する がオンのときだけ）
    R-->>U: 最新リリース（draft・prerelease・タグ不正は除く）
    U->>U: 現在の版と比べ、新しいときだけ Available にする
    WV->>H: GET /update/notice（load・60 秒ごと・更新中は 1 秒ごと）
    H->>U: Status
    H-->>WV: UpdateNotice のフラグメント（固定文言だけ）
    WV->>H: POST /update/apply（「更新する」。CSRF トークンつき）
    H->>U: ApplyAsync（別 goroutine。更新中・新しい版なしなら何もしない）
    U->>R: Download SHA256SUMS → Download アセット（一時フォルダへ）
    U->>U: SHA-256 を SHA256SUMS の行と比べる
    U->>I: Install（検証済みのファイル）
    U->>M: Quit（アプリを終了）
```

- 状態の遷移・失敗の種類・固定文言・読み直しの間隔は [機能要件 §4.10](../requirements/functional.md)。画面は 2 つのルートだけで、どちらも失敗してもメイン画面を壊さない（通知の領域だけを返す）。`updatehandler` は `repository/`・`app/` を import しない
- `Run` は設定の変更通知（`SettingsReader.Subscribe`）を購読し、「自動で確認する」がオフの間は確認しない。オフからオンへ戻したら次の周期を待たずに確認する。確認は直列で、更新中は確認しない
- 更新は `Run` の寿命に結ぶ（HTTP リクエストより長く動く）。15 分で打ち切り、失敗したら一時フォルダを消して種類（`download`・`verify`・`install`）を状態に入れる
- 適用は OS ごと: Windows は `ShellExecute` でインストーラを起動してから `Quit`。macOS は `.app` を差し替え、アプリの終了を待って開き直す補助プロセス（`/bin/sh`。pid・パスは引数）を起動してから `Quit`。単一インスタンスのロックがあるため、補助プロセスは終了を待ってから開く。Linux は更新ファイルが無く `ErrUnsupported`（`Enabled()` が false で、通知も確認もしない）
- GitHub への通信は repository/release の専用クライアントだけで、swarm-console の token・ヘッダーを渡す経路がない（§7）

## 6. ウィンドウ・プロセスの挙動

| 操作 | 挙動 |
|------|------|
| ウィンドウを閉じる | 終了せずトレイに常駐する。通知用ポーリングは通知オンの間は継続する |
| トレイのメニュー | 「開く」「終了」（終了でプロセスを終了し、スケジューラを止める）。通知オフ・取得失敗の状態はトレイのアイコンに出さない（最小構成） |
| 2 つ目の起動 | 単一インスタンスのため起動せず、既存インスタンスのウィンドウを前面に出す。ディープリンク引数があれば既存インスタンスで処理する（`SingleInstanceOptions.OnSecondInstanceLaunch`、データは信頼できない入力として検証。NFR-AVL-6） |
| 最小化・OS サスペンド | 画面更新ポーリングは止まる（§5.2）。通知用ポーリングはスケジューラが動き続ける |

## 7. セキュリティ境界

```mermaid
graph LR
    JS[WebView の JS<br/>HTMX のみ] -- 接続 ID・セッション ID・下書き ID のみ --> Handler[Gin ハンドラ]
    Handler --> Svc[service]
    Svc --> Repo[repository]
    Repo -- token（メモリ上）+ HTTP --> Console[swarm-console]
    Repo --> Key[(OS 秘密領域)]
    Repo --> DB[(SQLite<br/>token なし)]
```

- token は repository 層の中だけで扱い、ハンドラ・テンプレート・ログに値を渡さない。ドメイン型の `Connection` は token を持たない（秘密領域のキーだけを持つ）。操作の接続（ops スコープ）の token も同じ扱いで、漏れたときはホストの `swarm-console token revoke <名前>` で失効する（NFR-SEC-13）
- アセットハンドラは WebView のみから呼ばれる（TCP ポートなし）。それでも画面の状態変更ルート（POST/DELETE）には CSRF トークンを要求する（`<body hx-headers='{"X-CSRF-Token":"…"}'>` で配布。トークンはプロセス起動ごとに生成）
- CSP: `default-src 'self'`、`connect-src 'self'`、`script-src 'self'`（`unsafe-eval`・`unsafe-inline` なし）、`style-src 'self'`、インラインスクリプトなし（NFR-SEC-9）。HTMX は `<meta name="htmx-config" content='{"allowEval":false,"includeIndicatorStyles":false}'>` で eval とインラインスタイル注入を止める。外部ホストへは WebView から一切アクセスしない
- フォント: Sora・Noto Sans JP（JIS X 0208 サブセット）・JetBrains Mono・Symbols Nerd Font Mono を同梱する（woff2。`static/src/fonts/` → generate で `static/dist/fonts/` → `/static/fonts/`）。`app.css` の `@font-face` で配り、Symbols Nerd Font だけ `unicode-range` を PUA に絞る。`font-sans` は Sora → Noto Sans JP → Symbols Nerd Font、`font-mono` は JetBrains Mono → Symbols Nerd Font（ペイン詳細の `pane_tail` の本文に混ざる Nerd Font のアイコンを字形で出す。Issue #102）。CSP は変えない（`default-src 'self'`。NFR-SEC-9）
- ロゴ・アイコン: Nefos Monitor v5c（輪＋ゆるい波）。画面上部のロゴ（`layout` の `logo`。`static/src/img/lockup-{light,dark}.svg` → generate で `static/dist/img/` → `/static/img/`。ダークは `<picture>` の `prefers-color-scheme` で切り替える。CSP は変えない）、デスクトップのアプリアイコン（`build/appicon.png`・`build/windows/icon.ico`・`build/darwin/icons.icns`）、Android のランチャーアイコン（アダプティブ。前景 `ic_launcher_foreground.xml` は輪と波のベクター（bone）、背景 `ic_launcher_background.xml` は統一枠の地 #1c1c1a と光のベクター。枠の形は OS のマスクに任せる）。デスクトップのアプリアイコンは Ousiass の統一枠（円弧の角丸 23.5%・地 #1c1c1a・影なし）で、素材（`appicon.png`・`.ico`・`.icns`）をそのまま置く。描き直さず、16・32 px も素材の PNG を使う。`.ico`・`.icns` の 64 px 以下は手で描き直した素材（フラットタイル。1024 からの縮小ではない）で、ビルドで `appicon.png` から作り直さない（`wails3 generate icons` は使わない。素材を差し替えるときは `.ico`・`.icns` ごと置く）
- デザイントークン: 色・角丸・文字サイズ・フォント・影は `app.css` の `:root`（ライト）と `prefers-color-scheme: dark` で定義し、Tailwind の `@theme` から参照する（`bg-bone` `text-ink` `text-mute` `bg-surface` `border-border` `bg-accent` `bg-accent-soft` `text-danger` など）。Tailwind の既定色は無効。ペイン・使用率の状態色は `format/tone.go` が返すトークンのクラスが唯一の出所（NFR-DSG-1）
- 画面に出す文字列はすべて Templ のエスケープに任せ、HTML として解釈しない（`templ.Raw` を使わない。NFR-SEC-10）
- MCP の許可リスト: 接続の種類ごとに、見るだけ（`/report`）は `sessions_list`・`report`・`pane_tail`・`ask_card`、操作（`/ops`）はそれに `ask_pick`・`send_text`・`send_escape`・`pane_start`・`pane_close`・`dir_list`・`skill_list` を足した 11 個。リストは repository/report 内の種類別の定数で、送信前（呼び出し口）と送信内容（`roundTripper`。URL の path が `/report` なら 4 つ、`/ops` なら 11 個）の二重で検査する。許可外のツール名は呼び出し時にエラーにし、見るだけの接続に操作系ツールを呼ぶと通信せずに `tool_not_allowed` で断る（NFR-SEC-1）
- 操作の安全: 中断・終了は確認ダイアログを経ないと送らない（`confirm=true` が無ければ `send_escape` を呼ばない）。質問カードの選択肢は押したらすぐ送る代わりに、送信中の全ボタンの無効化とサーバー側の排他で二重送信を防ぐ（NFR-SEC-12）
- GitHub への通信（新しい版の確認・更新ファイル）: `repository/release` の専用の `http.Client` だけが行い、`repository/report`（swarm-console。tailnet の許可リスト）とは別。接続先は `api.github.com`・`github.com`・`objects.githubusercontent.com`・`release-assets.githubusercontent.com` への https のみで、`internal/domain/update`（`CheckURL`・`AllowedHosts`）がコードに固定する（設定・環境変数では変えられない）。リダイレクトも 1 回ごと（最大 5 回）に同じ検査を通し、`guard`（`RoundTripper`）が全リクエストの直前に `Authorization`・`Proxy-Authorization`・`Cookie` を外す。`net.Dialer.Control` が名前解決後のアドレスを見て、ループバック・プライベート・リンクローカル・tailnet（`100.64.0.0/10`）には接続しない。プロキシは使わず、圧縮は無効（途中切れの検出のため）。適用するのは SHA-256 が同じ Release の `SHA256SUMS` と一致したファイルだけ。展開・差し替えの安全は NFR-SEC-15〜19
- アプリ自身の版は `internal/buildinfo.Version`（リポジトリでは `dev`）。リリースのビルドだけが `.github/scripts/set-version.sh` でタグの `X.Y.Z` に書き換える（[環境構築 §5.5](../environment/setup.md)）

## 8. Lit 導入時の規約（初版では未使用）

初版では Lit コンポーネントを作らない。導入するときは HALT の規約に従う。

- 使用基準: リアルタイム編集・複雑な DnD・Canvas/WebGL・WebSocket 同期のいずれかに該当する場合のみ。HTMX で足りる箇所には使わない
- 命名: `<sv-{feature-name}>`（プレフィックス `sv`）
- `static/src/components/{feature-name}/{feature-name}.ts` に置き、esbuild で `static/dist/js/` にバンドルする。`lib/api.ts` 経由でのみ API を呼ぶ（直接 `fetch()` を使わない）
- URL・権限は Templ が属性で注入する（HATEOAS）。HTMX は Lit を含む領域を swap しない
- この時点で Huma の `/api/v1/...` を追加し、`esbuild`・`@web/test-runner` を導入する

## 9. ビルドと開発

| 対象 | ツール | 備考 |
|------|-------|------|
| Templ → Go | `templ generate`（`--watch`） | `_templ.go` と `static/dist/` はコミットしない。`task generate` で生成する（[環境構築](../environment/setup.md)） |
| CSS | Tailwind CLI（`static/src/css/app.css` → `static/dist/css/app.css`） | 本番は minify |
| JS | HTMX を `node_modules` から `static/dist/js/htmx.min.js` へコピー。`static/src/js/app.js`・`static/src/js/modal.js` を `static/dist/js/` へコピー | `response-targets` 拡張も同様。`app.js`・`modal.js` はバンドル不要の静的ファイル |
| アプリ | `wails3 build`（`-tags production`）/ `wails3 dev` | `static/dist/` は `go:embed` でバイナリに同梱。バイナリ単体で外部アセット不要 |
| パッケージ | Windows: NSIS インストーラ（URL スキーム登録に必要）、macOS: `.app`（`Info.plist` の `CFBundleURLTypes`） | `build/config.yml` の `protocols:` で `swarm-viewer` を宣言する |

- 静的ファイルの `Cache-Control` は埋め込み配信のため `no-cache` でよい（ネットワーク配信ではない）

## 10. テスト戦略

| レイヤー | 手法 | 検証内容 |
|---------|------|---------|
| domain | ユニットテスト | 状態遷移の検知・重複抑止（`asking`→`asking` は再通知しない、離脱→再突入は再通知）、URL 検証の境界値（NFR-QLT-2。path は `/report`・`/ops` ちょうどだけ）、未知の `state`・`kind` の扱い、操作ツール結果のパーサ・`operation` の分類 |
| repository/report | 固定サンプルの応答 + スタブ HTTP サーバー | report・sessions_list・`pane_tail`・`ask_card`・操作ツールのパース、401/403/`isError` の変換、タイムアウト、種類別の許可リスト（見るだけで操作系ツールは通信せずに拒否、送信内容の検査） |
| repository/store | 一時ファイルの SQLite | マイグレーション、通知済み記録の上限（NFR-DAT-3） |
| service | fake repository | ポーリングの single-flight、通知スケジューラ（フェイククロック。固定時間の待ちに頼らない。NFR-QLT-3）、`PaneService` の種類の確認・同じペインの排他・`needs_repair` |
| web/handler・Templ | `httptest` + HTML アサーション | フルページ/フラグメントの返し分け、エラー・古いデータ表示、token が HTML に含まれないこと、見るだけの接続で操作部品が出ないこと・操作ルートが 403 で偽コンソールへの通信が 0 件であること、確認なしの `escape` が `send_escape` を呼ばないこと、ログに本文が出ないこと（NFR-QLT-4） |
| E2E | Playwright（ブラウザで Gin を直接叩くモード）+ 実機確認 | HTMX の更新・タブ切り替え。Wails 固有（トレイ・通知・URL スキーム）は実機で確認する |

## 11. 未確認事項（実装時に実機で確認して確定）

| # | 項目 | 確認内容 |
|---|------|---------|
| 1 | go-sdk と swarm-console（ステートレス運用） | `initialize`→`tools/call` の組み合わせで通るか。クライアント `Close` 時の `DELETE` が 405 で返ったときの扱い（ログにエラーが出ても動作に影響しないか）。`Accept: text/event-stream` に対する応答が単発 JSON か SSE か。Android 版のクライアント（`data/report`）は公式 SDK を使わず、同じ手順（`initialize` → `notifications/initialized` → `tools/call`。セッション ID が返ったときだけ終了時に `DELETE`、その応答は見ない。応答は単発 JSON と SSE の両方を読む）を OkHttp で実装している。実際の swarm-console との疎通は MockWebServer で模した範囲で、実機での確認はデスクトップ版と同じく未確認 |
| 2 | Wails v3 のトレイ・通知 | Windows 11 / macOS で、ウィンドウを閉じてトレイ常駐する挙動、通知クリックからのウィンドウ前面化、未署名アプリの通知許可 |
| 3 | URL スキームの実機登録 | NSIS インストーラ・macOS `.app` の外では登録されない。`wails3 dev` ではディープリンクを検証できないため、**Release の成果物をインストールして確認する**（[環境構築 §5.5](../environment/setup.md)）。手順: (1) Release の `SHA256SUMS` と成果物の `sha256sum -c`（Windows は `Get-FileHash`）が一致することを確かめる。(2) Windows 11: インストーラを実行し（管理者権限）、アプリを一度起動して閉じる。`Win+R` または `Start-Process` で `swarm-viewer://pair?v=1&url=…&token=…` を開き、アプリが起動／前面化してペアリング画面に値が渡ることを確かめる。レジストリ `HKEY_CLASSES_ROOT\swarm-viewer` の登録も確認する。(3) macOS: zip を展開した `.app` を README の回避手順で一度起動し、ターミナルで `open 'swarm-viewer://pair?v=1&url=…&token=…'` を実行してアプリが開くことを確かめる。`plutil -p swarm-viewer.app/Contents/Info.plist` で `CFBundleURLSchemes` に `swarm-viewer` があることも確認する。(4) アプリが起動済みの状態と未起動の状態の両方で試す。確認用の `url`・`token` にはダミーの値を使い、発行済みの本物の接続文字列は使わない（README の「ペアリング」のとおり、ディープリンクは OS のプロセス引数や履歴に残る） |
| 4 | `SetURL` による遷移 | WebView の履歴・フォーカス・`hx-` 状態が遷移後に正しく初期化されるか |
| 5 | `visibilityState` | WebView（WebView2 / WKWebView）で最小化・トレイ格納時に `hidden` になるか |
| 6 | OS サスペンドからの復帰 | 通知スケジューラ（`Clock` の ticker）がサスペンド後に遅れず発火するか、復帰時の即時取得（NFR-AVL-4）を WebView の `visibilitychange` だけで満たせるか。足りなければ Wails の電源イベントを使う |
| 7 | WebKit WebView（macOS）とリダイレクト・`HX-Redirect` の挙動 | Wails の v3 アセットサーバーのコメントは `http.Redirect` が WebKit の WebView（macOS/Linux）で動かないとしている。このためアプリは通常モードで 3xx を返さず（フルページはその場に描画、HX の移動は `HX-Redirect`）、実機での確認は未実施。残る確認: (a) macOS の WKWebView で `/` の初回表示・接続切替・ペアリング確定後の遷移が正しく描画されるか、(b) htmx の `HX-Redirect`（`window.location` への遷移）がアセットサーバー経由の同一オリジンで効くか、(c) `/` をその場に描画した画面でリロード・戻る・`SetURL` 後の履歴が破綻しないか、(d) セッション名に `/` を含む URL（`%2F`）がアセットサーバーで途中でデコードされず Gin に届くか |
| 8 | Android: cleartext（http）の許可と IP 範囲指定 | 公式ドキュメント（Network Security Config。2026-11-05 に確認）は、cleartext をアプリ全体で許可する `base-config cleartextTrafficPermitted="true"` と、ドメイン名単位の `domain-config` を記載している。IP の範囲（`100.64.0.0/10`）の指定方法の記載は見つけられていない（**未確認**。できない見込み）。確認: (a) 実機（Galaxy Fold7）で `base-config` の許可だけで `http://<tailnet-ip>:48120/report` に繋がること、(b) `domain-config` に tailnet の IP リテラルを書いたときの挙動（範囲指定・サブドメイン指定が効かない場合はアプリ全体の許可のままにし、URL 検証 NFR-SEC-4・5 で守る）。cleartext をアプリ全体で許可する方針は確定済み |
| 9 | Android: token の Keystore 保存方式 | **方式は (A) に確定**（Issue #18）: Android Keystore で作った AES-256-GCM 鍵（エクスポート不可）で token を暗号化し、暗号文を DB と別のアプリ専用ファイル（`noBackupFilesDir`）に接続 ID ごとに保存する。EncryptedSharedPreferences（Jetpack Security）は非推奨（公式の API リファレンス `androidx.security.crypto` が各クラスを deprecated と記載。2026-11-05 に確認）で、推奨される代替の公式手順は見つけられていない。採用しなかった案: (B) Tink（AEAD、`AndroidKeysetManager`）＋ DataStore（依存が増える割に、守る対象が接続あたり 1 件の短い文字列で、(A) で足りる）。暗号文は接続 ID を認証データに含め、別の接続のファイルとして差し替えても復号できない。復号できない（鍵の消失・暗号文の破損）token は「token なし」として再ペアリングへ誘導する（実装は `data/secret`）。実機で確認する残り: 端末の Keystore（TEE / StrongBox）で鍵が作れること、アプリの再インストール・端末の復元・ロック画面の変更後に、復号できる／できないときに再ペアリングへ誘導できること。どの方式でも、DB・ログ・画面・バックアップに平文を出さない（NFR-AND-SEC-2） |
| 10 | Android: QR 読み取りライブラリ | **CameraX 1.4.2 ＋ ML Kit Barcode Scanning の同梱モデル版（`com.google.mlkit:barcode-scanning` 17.3.0）に確定**（Issue #19。版は `android/gradle/libs.versions.toml`）。理由: (1) 同梱モデル版は Google Play 開発者サービスなしで動き、モデルのダウンロード待ちもない（公式ドキュメント「Barcode scanning」、2026-11-05 に確認。同梱は約 2.4 MB の増加、Play 開発者サービス版は約 200 KB の増加だがモデルを Play 開発者サービス経由でダウンロードする）。サイドロード配布（Play 非対象）の端末でも確実に動かしたい。(2) CameraX は `Preview`・`ImageAnalysis` の `ProcessCameraProvider` で、ML Kit の `InputImage.fromMediaImage` に直接渡せる（公式ドキュメントの手順どおり）。(3) 採用しなかった案: Google code scanner（呼び出し側のカメラ権限が要らない一方、Play 開発者サービスに委譲する）、ZXing（ML Kit の同梱モデル版で足りるため追加しない）。**カメラ権限は QR 読み取り画面を開いたときだけ要求する**。確認済み（Android 15 の x86_64 エミュレータ）: 「QR を読み取る」を押すまでは `CAMERA` が未付与で、押すと権限ダイアログが出ること、拒否すると「貼り付けに戻る」の案内が出て貼り付け・ディープリンクが使えること、許可すると読み取り画面が開くこと。残る確認: 実機（Galaxy Fold7）の背面カメラで、接続文字列（§2.1。上限 4,096 バイトに近い長さを含む）の QR を読み取れること（エミュレータでは QR のデコードは未確認） |
| 11 | Android: Doze・アプリスタンバイ中の通知の遅れ | WorkManager の周期ジョブの最小間隔は 15 分（公式ドキュメント。2026-11-05 に確認）。ただし実行時刻は制約と OS の最適化に依り、Doze・スタンバイ・バッテリー最適化でさらに遅れうる。遅れの大きさは**未確認**。確認: 画面オフ・端末放置の状態で `asking` を発生させ、設定した間隔（15 / 30 / 60 分）に対し通知までの実測の遅れを記録する。バッテリー最適化の対象から外した場合との違いも記録する。結果は設定画面の注意書きと本表に反映する |
| 12 | Android: Tailscale のオン/オフ時の挙動 | 端末の Tailscale アプリ（VPN）が切れているとき `unreachable` になり、直前の表示を残して失敗を併記すること。オンに戻したあと次の周期（画面更新・通知用の確認）で回復すること。Tailscale の VPN が常時接続でない状態での、バックグラウンドの確認の挙動。viewer は Tailscale を制御しない（NFR-ENV-4 と同じ） |
| 13 | Android: 通知権限（`POST_NOTIFICATIONS`）を拒否したとき | 拒否後も画面更新は動き、通知だけが出ないこと。設定画面にシステムの通知設定を開く案内が出て、許可後に通知が出ること（Android 13 以降）。通知チャンネルの重要度をシステム設定で変えたときの挙動 |
| 14 | Android: 折りたたみ⇔展開の切替 | Galaxy Fold7 で折りたたみ時と展開時の WindowSizeClass がそれぞれ何になるか。切替で選択中のセッション・スクロール位置・表示内容が保たれること。切替中に `report` の取得が重複しないこと |
| 15 | Android: 端末再起動後の通知ジョブの再開 | 再起動後、アプリを一度も開かなくても周期ジョブが再開して通知が出ること。通知オフの設定が再起動後も保たれ、ジョブが走らないこと |
| 16 | 操作モード（`/ops`）の実機確認 | 実際の swarm-console の `/ops` に対し、ops スコープの token で `ask_pick`（`n`・`text`、`cursor_mismatch`）・`send_text`（`accepted: false`）・`send_escape`・`dir_list` → `pane_start`・`pane_close`（`exit_timeout`）が仕様どおり動くこと。`report` スコープの token で `/ops` に繋いだときの 403。デスクトップ（WebView の確認ダイアログ・5 秒ごとの自動更新・最小化中の停止）と Android（Galaxy Fold7 の閉じ / 開き・親指での操作）の使い勝手。自動テストは偽の swarm-console の範囲で、実機での確認は未実施 |
| 17 | 最初のタスク（`skill_list`・`pane_start` 直後の入力） | (a) swarm-console に `skill_list` が未実装であること（viewer が前提とするインターフェースの要望。`skill_list` はツール名の仮称で、実装後にツール名・引数・返り値・`invoke` を確定する。swarm-console 側の Issue は別途起票が必要）。(b) `pane_start` が `ok: true` で返った直後の `state` が `idle`（入力可）になっているか（omp・claude・codex それぞれ。`idle` 以外のときは本仕様どおり最初のタスクを送らない）。(c) スキルが `cwd`（プロジェクト）ごとに異なる場合の一覧の範囲（`skill_list` に `cwd` を引数として足す必要があるか）。(d) 複数行の本文を `send_text` で送ったときの各エージェントでの解釈（改行が送信になるか）。(e) `invoke` の構文がエージェントごとに違っても、`invoke` をそのまま送れば足りるか |
| 18 | 更新（Windows）の実機確認 | Release の NSIS インストーラ（`swarm-viewer_vX.Y.Z_windows_amd64_installer.exe`）で入れた古い版から、「更新する」で (a) インストーラ（`ShellExecute`）が起動して管理者権限の確認（UAC）が出ること、(b) アプリが終了してインストーラが旧版を上書きできること（実行中の exe がロックされないこと）、(c) インストール後に新しい版へ更新されていること、(d) SmartScreen の警告（unsigned。NFR-DST-2）の見え方、(e) UAC を拒否したときの挙動（`ShellExecute` が成功した時点で `Quit` するため、UAC を拒否してもアプリは閉じる可能性がある）。自動テストはインストーラの起動を偽物に差し替えており、**実機の確認は未実施**（Windows のランナー・実機がないため） |
| 19 | 更新（macOS）の実機確認 | Release の zip から入れた古い `.app`（`/Applications` など）から、「更新する」で (a) 実行中の `.app` の差し替え（同じフォルダに作業用フォルダ `.swarm-viewer-update-*` を作れること。管理者権限を要するフォルダでは書き込めず `install` の失敗になる）、(b) 補助プロセスが終了を待って新しい `.app` を開き直すこと（単一インスタンスのロックに邪魔されないこと）、(c) Gatekeeper・App Translocation（隔離属性つきのまま `~/Downloads` から実行している `.app` は読み取り専用の別の場所から動くことがあり、差し替えできない場合がある）の影響、(d) 差し替え後の新しい `.app`（unsigned）が警告なしに開けること（新しいファイルのため Gatekeeper の警告が出る可能性がある）、(e) Intel・Apple Silicon の両方。自動テストはファイルシステムの差し替え・補助プロセスのスクリプトまでで、**実機の `.app` での確認は未実施**（macOS のランナー・実機がないため） |
| 20 | 更新（Android）の実機確認 | Galaxy Fold7 で、署名済みの古い APK から、「更新する」で (a) 「このアプリからのインストール」の許可の設定画面が開き、許可して戻ったあと押し直せること、(b) システムのパッケージインストーラが APK を開き（FileProvider の読み取りの許可が通ること）、署名が同じため上書きインストールできること、(c) 署名が違う APK をアプリがインストーラへ渡さないこと、(d) 更新後にアプリが新しい版で起動すること。エミュレーター・偽のリリースサーバー（デバッグビルドの `-PupdateLatestUrl`）での動作確認は Android 版の作業で行っているが、**実際の GitHub Release に対する確認と実機（Galaxy Fold7）での確認は未実施**。release 署名証明書の指紋は `android/README.md` |
| 21 | 更新の通信（GitHub Releases）の到達性 | 更新は GitHub に**認証なしで**アクセスする（token・認証ヘッダーを送らない。NFR-SEC-15）ため、`ousiassllc/swarm-viewer` が**公開（public）**のときだけ最新リリースとアセットを取得できる。リポジトリは公開済みで、2026-11-28 時点で認証なしの `releases/latest` が 200 で最新リリース（v0.1.19）とアセットを返すことを確認した（非公開に戻すと 404 になり、アプリは「新しい版なし」として扱い、通知も失敗表示も出さない）。残る確認は、実際の GitHub Release に対して通知 → 更新ができること（`SHA256SUMS`・アセットの取得（リダイレクト先のホストが許可リストに含まれること）。#18〜#20）。自動テストは偽の取得元・`httptest` の範囲で、**アプリから実際の GitHub への通信は未確認** |

## 12. Android 版の構成

Android 版は同じリポジトリの `android/` ディレクトリに置く（Kotlin + Jetpack Compose のネイティブアプリ）。デスクトップ版と同じ swarm-console の `POST /report`・`POST /ops` に接続し、見るだけの接続は閲覧だけ、操作の接続のときだけ質問への回答・送信・中断・起動・終了もできる。共通の仕様（接続先・種類別のツール・接続文字列・検証規則・`report` の読み方・通知の規則）は変えない。固有の設計は [Android 版の設計](../android/overview.md)、要件は[機能要件 §12](../requirements/functional.md)・[非機能要件 §10](../requirements/non-functional.md)を参照する。

### 12.1 技術選定（確定）

| 論点 | 決定 | 理由・採用しなかった案 |
|------|------|----------------------|
| 技術スタック | Kotlin + Jetpack Compose（Material 3） | ネイティブ志向に合い、WorkManager・通知・Keystore・折りたたみ対応（WindowSizeClass）を一次の API で扱える。不採用: Wails v3 の Android ビルド（公式が experimental としており、通知・バックグラウンド実行・Keystore を Go から使う手段も公式の対応表に記載がない。https://wails.io/status/ ）、Flutter、Compose UI + gomobile（.aar の型制約・ビルド時間・NDK 依存が増える割に共有対象が小さい） |
| 最小 / 対象 Android | minSdk 29（Android 10）、targetSdk / compileSdk 35 | 利用者は本人・少人数で最新端末が前提。古い版の分岐を減らす |
| 配布・署名 | GitHub Releases で署名済み APK（サイドロード）。Google Play は対象外 | 少人数向けで、Play の審査・開発者登録が不要。debug 署名の APK は配布しない（[環境構築 §11](../environment/setup.md)） |
| バックグラウンド通知 | WorkManager の周期ジョブ（最小 15 分。既定 15 分、15 / 30 / 60 分から選択） | OS の制約に沿い電池に優しい。不採用: フォアグラウンドサービスでの常駐ポーリング（常時通知・電池消費。使わないため Android 14 以降のサービス種別は調べない）、FCM（swarm-console 側の変更が要る。即時性が足りなければ別 Issue） |
| ペアリング | 貼り付け + ディープリンク + QR 読み取り | スマホで長い接続文字列を受け渡す手間を減らし、token をチャット等に貼らずに済ませる。QR の中身は[API 仕様 §2.1](../api/endpoints.md) の接続文字列そのまま |
| Go コードの共有 | しない。仕様とテストベクタ（JSON）を共有する | 共有対象（検証・解析・状態遷移の検知）が小さく、gomobile のコストに見合わない。挙動の一致はテストベクタで担保する（§12.4） |
| リポジトリ構成 | 同じリポジトリの `android/` | 仕様書とテストベクタを 1 か所で保ち、仕様変更と両実装を 1 つの PR で揃えられる。CI はパス単位（`android/**`）で分ける |
| CI / リリース | GitHub ホストランナー（`ubuntu-latest`） | リポジトリは public で、標準の GitHub ホストランナーの実行時間は課金されない。JDK 17 は `actions/setup-java`、Android SDK は無ければダウンロードする。署名鍵のシークレットを使うのは release.yml の署名ジョブ（`build-android`）の署名の step だけ |
| レイアウト | WindowSizeClass で切替（Compact: リスト、Medium / Expanded: `layout` グリッド + 利用上限を横） | Galaxy Fold7 は折りたたみ時と展開時で幅が大きく違う |
| 画面更新間隔 | デスクトップと同じ（既定 10 秒、5 / 10 / 30 / 60 秒） | 表示中だけ動かし、バックグラウンドでは止めるため、電池・通信への影響は小さい |

### 12.2 ライブラリ

版は `android/gradle/libs.versions.toml` で固定する（`compileSdk` 35 を超える `minCompileSdk` の版は使えない。上限の理由は同ファイルの先頭コメント）。

| 役割 | 技術 | 備考 |
|------|------|------|
| UI | Jetpack Compose + Material 3 | WindowSizeClass でレイアウトを切り替える |
| HTTP / MCP | OkHttp | `/report`・`/ops` への `POST`（JSON-RPC 2.0 の `tools/call`）。公式 Kotlin SDK は使わず、種類別の許可リスト（見るだけ 4 つ・操作 11 個）のツールだけを呼ぶ薄いクライアントを自前で持つ。ハンドシェイクの要否（ステートレス運用）はデスクトップと同じ未確認事項（§11 #1）に含む |
| JSON | kotlinx.serialization | 未知のキーは無視、欠落は既定値（NFR-CMP-1・2） |
| 永続化 | Room（SQLite） | 接続・設定・スナップショット・通知済み状態（[ER §7](er.md)） |
| バックグラウンド | WorkManager | 周期ジョブ（[Android 版の設計 §3](../android/overview.md)） |
| 非同期 | Kotlin Coroutines | 通信・DB・ポーリングを `suspend` / `Flow` で扱う |
| token の保護 | Android Keystore | AES-256-GCM 鍵（エクスポート不可）で暗号化し、`noBackupFilesDir` に保存（§11 #9 で確定） |
| QR 読み取り | CameraX 1.4.2 + ML Kit Barcode Scanning（同梱モデル版 17.3.0） | §11 #10 で確定。`CAMERA` 権限は読み取り開始時だけ要求 |
| テスト | JUnit 4、kotlinx-coroutines-test、OkHttp MockWebServer、Turbine | 固定時間の待ちに頼らない（NFR-QLT-3） |

### 12.3 全体構成

```mermaid
graph TD
    subgraph Phone[Android 端末（Galaxy Fold7 ほか）]
        subgraph App[swarm-viewer（com.ousiassllc.swarmviewer）]
            UI[ui<br/>Compose 画面 / WindowSizeClass]
            Dom[domain<br/>検証・解析・通知判定（純 Kotlin）]
            Data[data<br/>OkHttp クライアント / Room / Keystore]
            Work[work<br/>WorkManager 周期ジョブ]
            Ntf[notify<br/>通知チャンネル・通知]
            Upd[data/update・service<br/>新しい版の確認・更新]
        end
        Room[(Room<br/>接続・設定・スナップショット・通知済み状態)]
        KS[(Android Keystore<br/>token の保護)]
        TS[Tailscale アプリ（VPN）<br/>tailnet 到達性]
    end
    Console[swarm-console<br/>tailnet IP:48120 /report・/ops]
    GH[GitHub Releases<br/>最新リリース・APK・SHA256SUMS]

    UI --> Dom
    UI --> Data
    Work --> Data
    Work --> Dom
    Work --> Ntf
    Data --> Dom
    Data --> Room
    Data --> KS
    UI --> Upd
    Upd -->|https のみ・別クライアント<br/>認証情報なし| GH
    Data -->|MCP tools/call<br/>Bearer: report / ops トークン| TS
    TS --> Console
    Ntf -.タップ.-> UI
```

- 依存は `ui` / `work` → `data` → `domain` の一方向。`domain` は Android の API・OkHttp・Room を import しない
- tailnet への到達は端末の Tailscale アプリ（VPN）に依存する。viewer は Tailscale を制御しない（NFR-ENV-4）。切れているときは `unreachable` として扱う
- WebView も TCP の待ち受けも持たない。デスクトップの NFR-SEC-3・NFR-SEC-9 は適用されず、token は Kotlin のコードの中だけで扱う

### 12.4 デスクトップとのコード共有範囲

| 共有するか | もの | 備考 |
|-----------|------|------|
| 共有する | 仕様（`docs/`） | 仕様の正本は 1 つ。Android 固有の設計だけ `docs/android/` に置く |
| 共有する | テストベクタ（`testdata/vectors/*.json`） | Go と Kotlin が同じファイルを読み、挙動の一致を保つ（[Android 版の設計 §8](../android/overview.md)） |
| 共有しない | Go のコード（`internal/`） | gomobile は使わない。domain のロジックは Kotlin で書き直す |
| 共有しない | UI・保存層・通知 | デスクトップは Wails + HALT + SQLite（`modernc.org/sqlite`）+ OS 通知、Android は Compose + Room + WorkManager |

- 仕様を変えるときは、ドキュメント・テストベクタ・Go・Kotlin を 1 つの PR で揃える

### 12.5 バックグラウンド実行

通知用の取得は WorkManager の周期ジョブ（一意名 `attention-check`）が、全接続・全許可セッションを順次取得して `detect` に流す。間隔は 15 / 30 / 60 分（既定 15 分）で、Doze・バッテリー最適化で遅れうる。通知オフの間はジョブを止める。詳細は [Android 版の設計 §3](../android/overview.md)。画面更新ポーリングは画面が見えている間だけ動かす（[同 §7](../android/overview.md)）。

### 12.6 セキュリティ境界

- **cleartext**: Android 9（API 28）以降は平文 HTTP が既定で禁止される。`http://<tailnet-ip>:48120` に繋ぐため、Network Security Config（`res/xml/network_security_config.xml`）でアプリ全体の cleartext を許可する。範囲指定ができない見込み（§11 #8）のため、宛先の制限は接続先 URL の検証（NFR-SEC-4・5。domain の `validateUrl`）が担う。この検証を通らない URL へは接続しない。tailnet（WireGuard）の暗号化を前提とする点はデスクトップと同じ（NFR-SEC-6）
- **token**: Android Keystore で保護した領域だけに保存する。Room・ログ・画面・バックアップに出さない。`allowBackup="false"` とデータ抽出ルールで全データをバックアップ・端末間転送から除外する
- **外部入力**: ディープリンク（Intent）と QR の中身は信頼できない入力として、接続文字列と同じ検証（`parsePairing`）を通し、確認画面で利用者が確定するまで保存しない
- **許可リスト**: 呼ぶツールは接続の種類ごとの許可リストのものだけ（見るだけ = `sessions_list`・`report`・`pane_tail`・`ask_card`、操作 = それに `ask_pick`・`send_text`・`send_escape`・`pane_start`・`pane_close`・`dir_list`・`skill_list`。NFR-SEC-1・NFR-AND-SEC-5）。許可リストは `data/report` の定数で、送信前と送信内容（`GuardInterceptor` が URL の path で 4 つ / 11 個）の二重で検査する。それ以外のツール名は呼べず、見るだけの接続に操作系ツールを呼ぶと通信せずに断る
- **操作の安全**: 見るだけの接続には操作の UI を出さない。中断・終了は確認ダイアログ（`AppDialog`）を経ないと送らず、送信中は `PaneDetailViewModel` の `busy` と `PaneService` の排他で同じペインの二重送信を防ぐ（NFR-AND-SEC-9）
- **表示**: ツール応答（`title`・`activity`・`note`・`pane_tail`・`ask_card` の質問文・選択肢）は常にテキストとして描画する（NFR-SEC-10 と同じ）
- **更新（新しい版の確認と APK の取得）**: tailnet 用とは別の `OkHttpClient`（`newUpdateHttpClient`）・別の許可リスト（`UpdateEndpoints.PRODUCTION`）で GitHub だけに通信する（https・443 のみ。リダイレクトは 1 回ごとに許可リストを検査。`Authorization`・`Proxy-Authorization`・`Cookie` を外す。名前解決の結果からプライベート・ループバック・tailnet のアドレスを除く）。`GuardInterceptor`（tailnet 用）には GitHub のホストを加えない。システムのインストーラを開くのは、APK の SHA-256 が `SHA256SUMS` と一致し、かつ APK の署名証明書が実行中のアプリと同じときだけ。`REQUEST_INSTALL_PACKAGES` と `FileProvider`（`exported=false`・`cacheDir/updates/` だけ）を宣言する（NFR-AND-SEC-6・7・10〜12）

### 12.7 テスト戦略（Android）

| レイヤー | 手法 | 検証内容 |
|---------|------|---------|
| domain | JUnit。`testdata/vectors/*.json` を読む表駆動 | `parsePairing`・`validateUrl`・`parseReport`・`parseSessions`・`detect`・`classify`・`usageTone`。token が `toString`・例外メッセージに出ない。ケース数の下限を検査 |
| data | MockWebServer・Room のテスト | 401 / 403 / `isError` の変換、タイムアウト、許可リスト、マイグレーション、接続削除での連鎖削除 |
| work / notify | `TestListenableWorkerBuilder`・フェイククロック | 順次取得、失敗の読み飛ばし、二重通知の防止、通知オフでのジョブ停止。固定時間の待ちに頼らない |
| ui | Compose のテスト | WindowSizeClass によるリスト / グリッドの切替、見るだけの接続に操作系のコントロールが無いこと、操作の接続で確認ダイアログを経ないと `send_escape`・`pane_close` を送らないこと |
| update（data・service） | MockWebServer・偽の `ReleaseSource`・`ApkInstaller`・`ApkSigners` | 版の比較、リリース JSON、`SHA256SUMS`、許可リスト・リダイレクト・資格情報の除去、SHA-256 と署名の検証、途中切れ・オフライン、自動確認オフでの通信 0 件、`src/testRelease` でリリースビルドが確認先を差し替えられないこと（NFR-AND-QLT-6） |
| 実機 | 手動（§11 #8〜#21） | cleartext・Keystore・QR・Doze・Tailscale・折りたたみ・再起動後の再開・操作モード（`/ops`）・最初のタスク（`skill_list`）・更新（Windows・macOS・Android・GitHub への到達性。#18〜#21） |

## 改訂履歴

| 版 | 日付 | 変更内容 | 変更理由 |
|----|------|---------|---------|
| 1.0 | 2026-11-03 | 新規作成。フロントエンドを HALT（Gin + Huma + Templ + HTMX、初版 Lit なし）、Wails v3、公式 Go SDK、SQLite、トレイ常駐で定義 | 初版 |
| 1.1 | 2026-11-03 | ディレクトリ構成を app・handler・middleware の詳細に合わせて更新。秘密領域ライブラリを確定 | コンポーネント設計との整合 |
| 1.2 | 2026-11-03 | トリガーフィルタ式を廃止し静的 `app.js` で可視性を制御。htmx-config と CSRF 配布方法を明記 | CSP（`unsafe-eval` なし）で htmx のフィルタ式が動かないため |
| 1.3 | 2026-11-03 | 生成物（`_templ.go`・`static/dist/`）をコミットしないと確定 | 環境構築ドキュメントでの決定 |
| 1.4 | 2026-11-04 | リダイレクト（302・303）を廃止しその場に描画・`HX-Redirect` に変更。初回描画をホストと通信しない方式にし、タブを snapshot 応答の OOB で更新。§11 に #7 を追加 | WebKit の WebView が `http.Redirect` を扱えないため。到達不能なホストで初回表示が遅れるため |
| 1.5 | 2026-11-04 | §11 #3（URL スキームの実機登録）の検証手順を「Release の成果物をインストールして確認」で確定 | Issue #3（release.yml で配布物を CI が作るようになったため） |
| 1.6 | 2026-11-05 | §7 にフォントの扱い（同梱の Symbols Nerd Font・PUA のみ・`static/dist/fonts/`）を追記 | Issue #9 |
| 1.7 | 2026-11-05 | Android 版の構成（§12）を追加。§11 に Android の未確認事項（#8〜#15）を追加 | Issue #15（Android 版の仕様書への反映） |
| 1.8 | 2026-11-05 | §7 のフォントをガイド指定の書体の同梱に改訂し、デザイントークンの置き場を追記 | Issue #30（Ousiass デザインガイド準拠） |
| 1.9 | 2026-11-08 | 操作モード（Issue #97）。§1 の HATEOAS・許可リスト、§3・§12.3 の構成図（`/report`・`/ops`、ops トークン）、§4.1 に `PaneService`・ペイン詳細のハンドラ・部品、§5.6 ペイン詳細と操作の通信フロー、§7・§12.6 の許可リストを種類別に、§10・§12.7 のテスト、§11 に #16（`/ops` の実機確認）を追加 | Issue #97（操作モード） |
| 2.0 | 2026-11-09 | 独立レビューの指摘とコード修正の反映。§4.1・§4.2 に `domain/ops`・`service/paneservice`・`web/panehandler`・`organisms/panedetail`・molecules の実在の名前（depguard の `web-handler` 規則が `panehandler` にも掛かる）、§5.6 に確認ダイアログ中の自動更新停止・`hx-sync`・`hx-preserve`・`P/close` の `confirm=true`・状態の再検査・`P/start` の 2 段階を追記 | Issue #97（独立レビュー ReviewDocs） |
| 2.1 | 2026-11-09 | 最初のタスク（Issue #103）。§4.1 に `P/start/skills`・`SkillPicker`・`StartTaskResult`、§5.6 の新しいセッションに `P/start/skills`（`skill_list`）・`pane_start` → `send_text` の続き・`resend=1` を追記、§7・§12 の許可リストを操作 11 個（`skill_list` 追加）に、§11 に #17（`skill_list`・`pane_start` 直後の入力の実機確認）を追加 | Issue #103（空きセッションへの最初のタスク） |
| 2.2 | 2026-11-10 | 新しい版の確認と自動アップデート（Issue #109）。§3 の構成図に更新と GitHub Releases、§4.1・§4.2 に `buildinfo`・`domain/update`・`repository/release`・`repository/installer`・`service/updater`・`web/updatehandler`・`organisms/update_notice`・`compose/update.go` と依存ルール（depguard の `web-handler` を `updatehandler` にも適用）、§5.7 更新の通信フロー、§7 に GitHub への通信の境界と版の埋め込み、§11 に実機の未確認事項 #18〜#20（Windows・macOS・Android）、§12.3・§12.6・§12.7 に Android の更新の構成・境界・テスト | Issue #109（新しい版の確認と自動アップデート） |
| 2.3 | 2026-11-10 | §11 に #21（更新の通信の到達性。リポジトリが private の間は認証なしの `releases/latest` が 404 になり、公開されているときだけ更新が動く）を追加 | Issue #109（実装確認で判明した前提） |
| 2.4 | 2026-11-28 | §4.1 のディレクトリ構成を実態に合わせて訂正（`app/theme`・`web/format`・`web/paths`・`web/webtest`、atoms の一覧、css の分割）。§4.2 の `app/` に `web/paths` の例外を追記。§11 #21・§12.1 の private の記述を公開済みの現状に、§12.1 の CI のランナーを GitHub ホストランナーに更新 | Issue #130・#134（ディレクトリ構成）、#126・#131（ランナー）、#127・#132（private の記述） |
| 2.5 | 2026-11-28 | §4.1 の atoms の一覧に `nav_link`（`atoms.NavLink`）を追加 | Issue #144・#146・#149（doc-drift） |
