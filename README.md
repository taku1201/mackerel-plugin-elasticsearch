# mackerel-plugin-elasticsearch

Elasticsearch の `/_cluster/health` を読み取り、Mackerel に Shard の状態を出力します。既定のグラフは `elasticsearch.shards` です。

## 実行例

```sh
go build -o mackerel-plugin-elasticsearch ./cmd/mackerel-plugin-elasticsearch
./mackerel-plugin-elasticsearch -endpoint http://localhost:9200
```

Mackerel エージェントの設定例です。実行ファイルのパスは配置先に合わせてください。

```toml
[plugin.metrics.elasticsearch]
command = "/usr/local/bin/mackerel-plugin-elasticsearch -endpoint http://localhost:9200"
```

## 接続設定

- `-endpoint` は必須です。HTTP または HTTPS のベース URL を指定します。末尾に `/es` があれば `/es/_cluster/health` に接続します。認証情報、クエリ、フラグメントは URL に含められません。リダイレクト先には接続しません。
- `-timeout` の既定値は `10s` です。応答の読み取りを含めた制限時間を正の値で指定します。
- Basic 認証を使う場合は `-username` と `-password` を指定します。コマンドラインの引数は他の利用者から見える場合があります。
- `-metric-key-prefix` で既定の `elasticsearch` を変更できます。

### HTTPS の証明書検証

`-ca-file` を指定したときだけ、指定した PEM ファイル内の証明書を信頼してサーバー証明書と接続先のホスト名を検証します。OS の信頼ストアは併用しません。未指定時は従来どおり検証を省略するため、認証情報を送る場合は `-ca-file` を指定してください。

```sh
./mackerel-plugin-elasticsearch -endpoint https://es.example.com:9200 -ca-file /etc/mackerel-agent/es-ca.pem
```

HTTP の URL に `-ca-file` を指定した場合や、ファイルを読み込めない場合、有効な証明書が 1 枚もない場合はエラーで終了します。検証に失敗した場合もメトリックを出力せずに終了します。

## 更新前の確認

従来は接続先 URL のパスを無視していました。更新前にパスを含む URL が意図した接続先を指しているか確認してください。

既定では稼働中のプライマリ、稼働中の全 Shard、割り当て遅延、初期化中、移動中、未割り当ての 6 系列を出力します。クラスタが red でも有効な値は出力します。

通信失敗、HTTP 200 以外の応答、不正な JSON、表示項目の欠落や null、`timed_out: true` の場合は全系列が欠測になります。診断を標準エラーに出力し、終了コード 1 で終了します。更新前に欠測が続いた場合の通知設定を確認してください。

[取得失敗時の設計判断](docs/adr/0001-cluster-health.md)

## 監視項目の追加

`-extended` を指定すると、同じ応答から次の 4 グラフに 6 系列を追加します。API の呼び出しは 1 回のままです。追加項目が欠けると既存の Shard も含めて全系列が欠測になるため、有効にする前にコマンドを手動で実行し、12 系列が出力されることを確認してください。

| グラフ | 項目 | 単位 |
|---|---|---|
| `availability` | 稼働中の Shard の割合 | % |
| `nodes` | 全ノード数、データノード数 | 台 |
| `tasks` | 保留タスク数、処理中のフェッチ数 | 件 |
| `queue` | タスクの最長待ち時間 | ミリ秒 |

## 開発時の確認

```sh
go test ./...
go vet ./...
make build
```

テストではローカルの模擬サーバーを使います。`make build` は macOS と Linux 向けに arm64、amd64 の実行ファイルを `build/` に作成します。
