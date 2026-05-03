# tail2discord

ログファイルの追記を監視して、行ごとに Discord Webhook に流し込む小さな Go ツール。

## 設定
プロジェクトルートに `.env` を置くか、環境変数で次を設定してください。

- `LOG_PATH` — 監視するログファイルのパス
- `DISCORD_WEBHOOK` — Discord の Webhook URL

サンプルは `.env.example` を参照してください。

## ビルド/実行
必要: Go 1.20+

```sh
cd /Users/pandas/dev/tail2discord
go build -o tail2discord
# .env を作成してから実行
./tail2discord
```

## 動作
- 指定ファイルが存在しない場合は作成されるまで待ちます。
- ファイルの末尾に追記された行を検出して Discord に `content` として投稿します。
- ローテーションでファイルが置き換わっても再オープンして継続します。
