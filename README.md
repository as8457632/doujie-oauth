<p align="center">
  <img src="assets/logo.png" width="96" height="96" alt="Doujie OAuth logo">
</p>

<h1 align="center">Doujie OAuth</h1>

<p align="center">
  Explicit Doujie domestic and Dola international sign-in entries for
  <a href="https://github.com/router-for-me/CLIProxyAPI">CLIProxyAPI</a>
</p>

<p align="center">
  <a href="https://github.com/wangxiaoshuai136/doujie-oauth/releases"><img src="https://img.shields.io/github/v/release/wangxiaoshuai136/doujie-oauth?label=release" alt="Release"></a>
  <a href="https://github.com/wangxiaoshuai136/doujie-oauth/actions/workflows/build.yml"><img src="https://github.com/wangxiaoshuai136/doujie-oauth/actions/workflows/build.yml/badge.svg" alt="CI"></a>
  <img src="https://img.shields.io/badge/CLIProxyAPI-v8.0.49%2B-4f46e5" alt="CLIProxyAPI v8.0.49+">
  <img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license">
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  Changelog: <a href="CHANGELOG.md">CHANGELOG.md</a>
</p>

Doujie OAuth adds the `doubao` provider to CLIProxyAPI. After you explicitly
choose a domestic or Dola international entry and finish sign-in, CPA gains
model discovery, native Anthropic Messages, OpenAI Chat Completions and OpenAI
Responses execution, plus normalized quota and reset-card support — no local
browser process and no enterprise CLI client.

> [!WARNING]
> This project is for open-source learning and technical exchange only. Commercial
> or unlawful use is prohibited. It is not affiliated with any company or
> trademark holder; all consequences of use are the user's responsibility. See the
> full disclaimer below.

## Two sign-in portals, one provider

The domestic and Dola international portals produce the same credential
(`"type": "doubao"`) and share one executor, but they use different sites,
request parameters and icons. They are registered as two separate OAuth entries
instead of switching regions automatically by IP or browser language.

| Portal | Entry | Notes |
| --- | --- | --- |
| Doujie (domestic) | `doubao` | Default domestic entry: opens the system browser for account/SMS sign-in |
| Doujie international (Dola) | `dola` | Default international entry: opens the system browser for Dola sign-in |

Only the two primary entries are shown in the login picker. Legacy and desktop
import provider identifiers remain accepted internally for older clients, but
they are no longer advertised as separate cards and never produce a QR code.

Account sign-in does not require scanning. The desktop entry imports the local
session without a phone. If Doubao is running and holds its cookie database open, the import fails
with a clear message: quit Doubao from the tray, then retry the entry.

The main domestic and Dola entries open an installed Chromium browser (Chrome,
Edge, Brave, Chromium or Vivaldi) in an isolated profile. Browser sign-in is
supported on Windows and macOS; Safari is not supported. Sign in there with the
phone number, password or SMS code you
already use; the plugin reads the resulting session through a loopback-only
DevTools connection. It never stores the account password. `doubao-account` is
kept as a legacy alias for existing clients.

On panels that render per-entry metadata (CPA v8.0.51+), each entry appears as
its own card with its own name and icon. Picking an entry picks the site; the
plugin never switches regions automatically.

- `doubao` and `doubao-desktop` produce domestic credentials.
- `dola` produces an international credential and requires a usable account and
  matching network environment.
- The Dola entry is optional and does not affect existing domestic accounts,
  models or quota data.

## Panel-agnostic by design

Everything user-facing is rendered by the host: OAuth tiles, config fields,
static assets and quota views all go through CPA's plugin ABI and management
API. The plugin works the same in CPA's
own Management Center or any other panel that speaks CPA's management API.

OAuth start and polling use CPA's authenticated management API. Public plugin
resources contain only static logos and the optional description declaration.
The plugin needs no local callback listener and no separate browser process.

## Features

- Separate domestic and Dola international account sign-in entries with no QR
  fallback; domestic by default, never auto-switching regions.
- Windows desktop session import to avoid phone/desktop account mismatch.
- Clear retry guidance when the desktop cookie database is locked.
- Default browser account sign-in for phone, password or SMS login without scanning.
- Native Anthropic Messages, OpenAI Chat Completions and OpenAI Responses
  execution.
- Text model catalog discovered from the signed-in account menu, including
  context windows and thinking levels.
- Deep-thinking and reasoning streaming.
- Real `5h` / `7d` quota windows, reset times and reset-card redemption.
- `samantha` direct channel and pluggable external signer.
- Per-credential concurrency control.
- Cross-platform prebuilt release archives.

## Supported models

Advertised model IDs carry a `doujie/` prefix by default (for example `doujie/glm-5.3-flash`) so they do not collide with same-named models from other providers; the tables below omit the prefix. Change it with `model_prefix`, or set it to `none` to disable. The executor still accepts unprefixed IDs and the legacy `doubao/` prefix.

### Dynamic text catalog

The text model list is not hardcoded. For the domestic entry, the plugin reads the signed-in account's Doubao model menu (`POST /alice/slot/action_bar_v3/brief_list`, `menu_conf_v2`) and registers exactly the models that account can use. The same response supplies each model's display name, context window (`total_window_size`) and thinking levels, so newly published server models appear without a plugin update.

- The catalog is cached per credential for 10 minutes. A failed lookup is cached for 45 seconds and returned as an error; there is no static text fallback.
- Models marked `need_upgrade` are not advertised.
- If a model is not in the account's menu, the request returns `400 model_unavailable` instead of a generic upstream error.
- The menu does not provide an output cap, so output limits are not advertised; the input limit equals the model's total window.
- The Dola international entry exposes only the domestically compatible `doubao` text model.

These IDs are stable API contracts for known menu entries; an entry appears only when the account's menu contains it:

| Stable model ID | Official menu entry | Notes |
| --- | --- | --- |
| `doubao` | 豆姐 Auto | Domestic default; also the only Dola text model |
| `doubao-pro` | 豆包 2.1 Pro | Menu key `5` |
| `doubao-seed-2.0-lite` | 豆包 2.1 Lite | Menu key `seed-lite-7b` |
| `doubao-seed-1.6` | 豆包 Seed 1.6 | |
| `doubao-seed-1.6-flash` | 豆包 Seed 1.6 Flash | |
| `deepseek-v4.1-flash` | DeepSeek V4.1 Flash | Work mode |
| `deepseek-v4-pro` | DeepSeek V4 Pro | Work mode |
| `kimi-k3.1-pro` | Kimi K3.1 Pro | Work mode |
| `kimi-k3.1-pro-high-speed` | Kimi K3.1 Pro High Speed | Work mode |
| `kimi-k3` | Kimi K3 | Work mode |
| `glm-5.3` | GLM 5.3 | Work mode |
| `glm-5.3-flash` | GLM 5.3 Flash | Work mode |
| `qwen4-max` | Qwen 4 Max | Work mode |
| `qwen3-8-max` | Qwen 3.8 Max | Work mode |
| `qwen3-8-flash` | Qwen 3.8 Flash | Work mode |

Menu entries without a fixed alias get an ID derived from their menu key, so a new server model keeps one stable ID across sessions.

Model IDs containing `think` or `reason` enable deep thinking automatically; `deep_think: true` forces it globally. `reasoning_effort` (and `reasoning.effort` in Responses) selects one of the levels the server reports for that model; unsupported levels fall back to the model default.

Domestic text models map to the Doubao desktop model-menu keys: `doubao` to Auto (`9`), `doubao-pro` to Doubao 2.1 Pro (`5`), and `doubao-seed-2.0-lite` to Doubao 2.1 Lite (`seed-lite-7b`). These requests use the client `/chat/completion` model-selection protocol; `endpoint: samantha` only affects requests without a model-menu mapping.

The newer Work-mode third-party models use the same menu protocol for DeepSeek, Kimi, GLM and Qwen. Availability, price multipliers and permission are controlled by the Doubao account, subscription and server-side rollout. The plugin only maps requests to the corresponding `model_item_key`; it does not bypass upstream subscription or quota checks, and it never advertises a menu entry the account cannot use.

### Video models

Video models are the only static list; they are appended to every domestic catalog.

`doubao-video` and `seedance-*` use the signed-in Doubao video agent. The first
chat request returns a short plan only. After the user confirms, set
`"confirm": true` (or send a second user message such as `确认生成`); the plugin
then submits one video task and returns the final MP4 URL in the normal chat
response.

```json
{
  "model": "doujie/seedance-2.0",
  "confirm": true,
  "messages": [{"role": "user", "content": "A sunset over the sea, slow dolly in."}]
}
```

`seedance-2.0-fast` supports one first-frame image. An OpenAI Chat `content`
array may include
`{"type":"image_url","image_url":{"url":"data:image/png;base64,..."}}`; the
plugin uploads it to the Doubao session and sends it as an `attachment_block`
with the Fast video message. Images must be PNG/JPEG and at most 5 MiB. Other
video models remain text-to-video. The plugin calls `/samantha/skill/pack` to
resolve the account's real model options, validates the requested model, and
submits the same top-level `chat_ability` object the web action bar uses:

```json
{
  "ability_type": 17,
  "ability_param": "{\"ratio\":\"16:9\",\"model\":\"seedance_v2.0_mini\",\"duration\":10,\"resolution\":\"720p\",\"input_box_content\":{\"user_input_content\":\"...\",\"reply_message_format\":\"生成视频：%s\"}}"
}
```

`conversation_mode` is `1`, and `mention_skill_list` / `mention_ext` stay empty.
The plugin never silently switches to an unrequested model:

| Requested model | Official value | Notes |
| --- | --- | --- |
| `doubao-video` | account default | Currently usually `seedance_v2.0_mini` |
| `seedance-2.0` | `seedance_v2.0_std` | Requires an enhanced subscription |
| `seedance-2.0-fast` | session Fast option | Supports first-frame image-to-video |
| `seedance-2.0-mini` | `seedance_v2.0_mini` | Default, usually available |
| `seedance-2.5` | from SkillPack | Only when the account actually exposes it |

If `Seedance 2.0` is rejected as subscription-only, use Fast or Mini.
`query_video_gen_info.remain_count` is an aggregate experience counter, not the
video-generation quota; the server still checks subscription and the 7-day video
quota.

Confirmed video tasks are isolated per credential: only one task can run for a
given auth file, the plugin checks `has_generating_task` before submitting, and a
quota response is converted into a per-account cooldown using the server's
`reset_at`. Subsequent calls return `429` with `Retry-After` instead of hitting
Doubao again. Operators can inspect and clear this state through the
authenticated management API:

- `GET /v0/management/doujie-oauth/video/status`
- `POST /v0/management/doujie-oauth/video/cooldowns/clear` with `{"auth_id":""}`

These routes are not public plugin resources.

### Companion video skill

The companion Python skill lives in its own repository:
[`wenbaolu6666-design/doubao-session-video`](https://github.com/wenbaolu6666-design/doubao-session-video).
It exposes the same signed-in-session video flow as a standalone CLI for agents
that cannot call the CPA plugin directly.

## Installation

Download the archive for your platform from
[Releases](https://github.com/wangxiaoshuai136/doujie-oauth/releases), place
the shared library in CPA's plugin directory, then enable it in `config.yaml`:

```yaml
plugins:
  enabled: true
  dir: /path/to/plugins
  configs:
    doujie-oauth:
      enabled: true
      endpoint: samantha
      signer: none
      max_concurrency: 3
      runtime: auto
      # workspace: D:\WenPaul\Documents
      # sandbox_auth_type: ask_risky
      # public_base_url: https://cpa.example.com
```

The store and shared-library name is `doujie-oauth`; the CPA credential
provider identifier remains `doubao`. See
[docs/USAGE.md](docs/USAGE.md) for login, configuration, quota and
troubleshooting.

Releases are created by GitHub Actions whenever a `v*` tag is pushed.

## Configuration

| Field | Type | Default | Values |
| --- | --- | --- | --- |
| `endpoint` | enum | `samantha` | `samantha`, `chat` |
| `signer` | enum | `none` | `none`, `external` |
| `signer_url` | string | empty | HTTPS URL, or plain HTTP on loopback, required by `external` |
| `bot_id` | string | Domestic default bot | Leave default to select the site bot by entry |
| `deep_think` | boolean | `false` | Force deep thinking for every request |
| `max_concurrency` | integer | `3` | 1–100 requests per credential |
| `public_base_url` | string | empty | Fallback CPA URL for static login result pages |
| `app_version` | string | `2.1.7` | Domestic client version identifier |
| `auto_open_browser` | boolean | `false` | Launch the isolated browser immediately when `true`; the default `false` returns a manual account sign-in link and launches the browser only after it is opened |
| `browser` | string | `auto` | `auto`, `chrome`, `edge`, or an absolute browser executable path |
| `runtime` | enum | `auto` | `auto`, `cloud`, `local`; work-mode tasks only |
| `workspace` | string | empty | Local directory used by `runtime: local`; `auto` selects local when set |
| `device_name` | string | host name | Local device name reported to Doubao |
| `sandbox_auth_type` | enum | `ask_risky` | `ask_always`, `ask_risky`, `always_allow` |
| `local_app_id` | string | chat app id | Override the app id used for local tasks |
| `client_os` | enum | `Windows` | `Windows`, `macOS`, `Linux` for the local desktop device |
| `model_prefix` | string | `doujie/` | Prefix for model IDs exposed to clients; set to `none` to disable |

## Development

The plugin implementation lives in [`go/`](go/). Tests run without network
access after modules are downloaded:

```sh
cd go
go mod download
GOPROXY=off GOSUMDB=off go test ./...
GOPROXY=off GOSUMDB=off go vet ./...
```

CI builds these release artifacts from a tag:

```text
doujie-oauth_<version>_linux_amd64.zip
doujie-oauth_<version>_linux_arm64.zip
doujie-oauth_<version>_darwin_amd64.zip
doujie-oauth_<version>_darwin_arm64.zip
doujie-oauth_<version>_windows_amd64.zip
checksums.txt
```

Each archive contains the correctly named `doujie-oauth.so`,
`doujie-oauth.dylib` or `doujie-oauth.dll`. Local native builds use
`make build`; `make package` creates the same archive format.

## Project layout

```text
.github/workflows/   CI tests, native builds and tagged releases
assets/logo.png      Main plugin logo
assets/doubao.png    Domestic sign-in icon
assets/dola.png      International sign-in icon
go/                  Go/cgo plugin implementation and tests
docs/USAGE.md        Operator installation and usage guide
scripts/             Windows desktop import helper
```

## License and disclaimer

[MIT](LICENSE)

This project is for open-source learning, protocol research and technical
exchange only. Commercial or unlawful use is prohibited. It is an independent
third-party implementation and is not affiliated with, endorsed by or sponsored
by any company or trademark holder. The software is provided "AS IS"; the
authors and contributors accept no liability for any direct or indirect
consequences of using, testing or distributing it. All risk remains with the
user.
