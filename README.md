# metadata-server

KVM/libvirt の仮想マシン向けに cloud-init の NoCloud データを配信する Go サーバーです。

## ローカル起動

Goの必要バージョンは [go.mod](go.mod) を参照。MySQL 8.4に既存DDLとseedを適用した開発専用DBを用意し、アプリ用ユーザーにはDML権限を付与する。[DB構成](docs/database-design.md)

```sh
umask 077
cp .env.example .env
```

.env の DB_NAME、DB_USER、DB_PASSWORD、DB_PORT を開発環境に合わせ、MANAGEMENT_API_TOKEN に `openssl rand -hex 32` で生成した値を設定する。シェルで読み込めるよう特殊文字を含む値はクォートする。

```sh
set -a
. ./.env
set +a
make run
```

既定では127.0.0.1:8080で待ち受ける。healthzはプロセスの稼働、readyzはDB疎通を確認する。

```sh
curl -fsS http://127.0.0.1:8080/readyz
curl -fsS -H "Authorization: Bearer $MANAGEMENT_API_TOKEN" http://127.0.0.1:8080/api/v1/instances
```

## 実装と検証

- [API仕様](api/openapi.yaml)・[VM登録とSeed取得の例](docs/api-design.md)
- [アーキテクチャ、トークン管理、sudoとHTTPSの制約](docs/architecture.md)
- [systemdユニット](deploy/systemd/metadata-server.service)・[専用Caddy設定例](deploy/caddy/Caddyfile)
- [MySQL 8.4を使うCI](.github/workflows/ci.yaml)

```sh
go fmt ./...
go vet ./...
go test ./...
go test -race ./...
go build ./cmd/server
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bin/metadata-server-linux-arm64 ./cmd/server
```

統合テストは127.0.0.1の専用MySQL 8.4、DB名・ユーザー名ともにmetadata_testで実行する。空のテストDBに既存DDLとseedを入れたうえでMETADATA_TEST_PORTとMETADATA_TEST_PASSWORDを設定する。ポート未指定の場合は統合テストをスキップする。専用DB構築の手順はCIにある。サービス用DBの設定はテストに流用しない。

systemdの配置先は実行ファイルが /usr/local/bin/metadata-server、設定が /etc/metadata-server.env（root所有・0600）。Caddy例はPiのLANアドレス、アプリはループバックで待ち受ける。管理APIはSSHポート転送などで到達できる。systemd・Caddyの実機導入とVMの起動検証は運用者が行う。
