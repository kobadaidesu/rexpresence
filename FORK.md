# このforkについて

[Luqueee/rexpresence](https://github.com/Luqueee/rexpresence) のfork。改造は `auto-project` ブランチにだけ入れ、`main` は作者のものと同じに保つ。

## 改造の内容

`-project auto` を付けて起動すると、Discordの1行目にプロジェクト名が付く（例: `Claude Code · my-app`）。

| 状況 | 表示されるもの |
|---|---|
| 普通のRexのペイン | 作業フォルダのgitルートのフォルダ名。gitでなければフォルダ名。ホームと `/` は出さない |
| ホームなどgitでない場所で起動したエージェント（Claude Code、Codexなど） | エージェントが動かしているシェルとコマンドの作業フォルダのうち、一番新しいもののgitプロジェクト。30分間覚えておく |
| herdrのペイン | herdrのフォーカス中のタブ名。番号のままのタブなら、上と同じ方法でプロジェクト名 |

あわせて、Claude Code、Codex、Gemini CLI、opencode、herdrの表示名を追加した（元は「Terminal」）。

herdrのロゴ（`https://raw.githubusercontent.com/herdrdev/herdr/master/assets/logo.png`）も出す。起動オプション `-herdr-icon` で出し方を選ぶ。

| 値 | 出し方 |
|---|---|
| `badge`（デフォルト） | Rexのロゴの右下に小さいバッジとして出す。マウスを乗せると「herdr」 |
| `logo` | 大きい画像ごとherdrのロゴに差し替える |
| `always` | herdrを使っていないときも、常に右下にバッジを出す |
| `logo-always` | herdrを使っていないときも、常に大きい画像をherdrのロゴにする |

画像は `-herdr-logo URL` で替えられる。背景を抜いた羊を `kobadaidesu/rex-assets` に置いてある: `herdr-sheep-light.png`（ダークテーマ向けの明るい羊）、`herdr-sheep-dark.png`（ライトテーマ向けの濃い羊）。herdr.devのサイトには、クリーム色の背景で角が丸い色違い（`https://herdr.dev/live/icons/herdr.png`、160×160）もある。
| `off` | 出さない |

切り替えるときは、使うオプションを全部付けて `install` し直す（自動起動の設定が作り直され、監視プロセスも再起動する）。

```sh
rexpresence install -project=auto -herdr-icon=logo
```

設定ファイル（`~/Library/LaunchAgents/com.rexpresence.agent.plist`）を直接書き換えない。先頭の `<!-- Managed by rexpresence. -->` が消えると、`status` も `install` も「unrelated LaunchAgent」と言って動かなくなる。そうなったら、このコメントを先頭（XML宣言の次の行）に戻してから `install` し直す。

ペインやタブを切り替えても経過時間はリセットしない。表示が1分以上消えたとき（Rexを閉じたときなど）と、rexpresence自体が再起動したときだけ0からになる。

コードは `internal/rex/agentproject.go`（推測）、`internal/rex/herdr.go`（herdrへの問い合わせ）、`internal/rex/rex.go`（組み込み）にある。

## このMacでの配置

| もの | 場所 |
|---|---|
| ソース | `~/.local/src/rexpresence`（`origin` = fork、`upstream` = 作者） |
| 動いているバイナリ | `~/.local/bin/rexpresence` |
| 1つ前のバイナリ | `~/.local/bin/rexpresence.previous`（更新スクリプトが作る） |
| 作者の配布版v0.7.2 | `~/.local/bin/rexpresence.v0.7.2-orig` |
| ログイン時の自動起動 | `~/Library/LaunchAgents/com.rexpresence.agent.plist`（引数 `-project=auto -herdr-icon=logo-always -herdr-logo=https://herdr.dev/live/icons/herdr.png`） |
| Rexのパレットのメニュー | `~/.config/rex/init.lua` の `require("rexpresence")` と `~/.config/rex/rexpresence.lua` |
| ロゴ | `https://raw.githubusercontent.com/kobadaidesu/rex-assets/main/rex-shell-icon.png`（`rexpresence card get logo`） |

## 作者の更新を取り込む

```sh
cd ~/.local/src/rexpresence
scripts/update-fork.sh
```

スクリプトがやること:

1. `upstream` を取得して、`auto-project` を `upstream/main` の上にrebaseする
2. テストを実行する（`TMPDIR` を短いパスにする。macOSのUNIXソケットのパスは約104バイトまでで、元の `TMPDIR` だとDiscordのテストが失敗する）
3. ビルドして `~/.local/bin/rexpresence` を入れ替える（前のものは `.previous` に残す）
4. ログイン時の自動起動を再起動して、`rexpresence status` を表示する
5. `auto-project` をforkにforce pushする（`--force-with-lease`）

入れ替えずにテストとビルドだけしたいときは `scripts/update-fork.sh --no-install`。

### rebaseが衝突したとき

衝突しやすいのは `internal/rex/rex.go` の `process` と `Watch` の中の `refresh`。作者の変更を活かしたうえで、次の3点が残るように直す。

- `process` が名前、作業フォルダ、ホーム、pidを返す
- `refresh` の中で、herdrなら `herdrFocus`、それ以外は `projectName` を呼び、gitでなければ `memory.recall(... commandProject(...))` を呼ぶ
- `label` にエージェントの表示名がある

直したら `git add` して `git rebase --continue`、それからスクリプトをもう一度実行する。

## やってはいけないこと

- `rexpresence update`（`upgrade`）は実行しない。作者の配布版で上書きされて、改造が消える。
- `brew install luqueee/tap/rexpresence` で入れ直さない。同じ理由。

## 戻し方

- 1つ前に戻す: `cp ~/.local/bin/rexpresence.previous ~/.local/bin/rexpresence && launchctl kickstart -k gui/$(id -u)/com.rexpresence.agent`
- 作者の配布版に戻す: `.v0.7.2-orig` を同じように戻して、`rexpresence install`（`-project` なし）を実行し直す。

## 動作がおかしいとき

- `rexpresence status` で `Watcher: not running` なら `launchctl kickstart gui/$(id -u)/com.rexpresence.agent`。自動起動は失敗で終わったときだけ再起動し、正常終了では再起動しない。
- 表示の中身は `rexpresence card preview line1` の `Top line` で確認できる。
- 作者のv0.7.2の `tests/update_cli_test.go` は `HOME` を差し替えずに `update` を実行するので、テストを流すと本物の監視プロセスが止まっていた。このforkでは直してある（作者にPRを送った: Luqueee/rexpresence#1）。
- Discordで「?」アイコンの「Rex」だけが出るときは、rexpresenceが止まっていて、Discordが起動中のRexを自分で検出している。
