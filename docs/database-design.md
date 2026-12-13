# データベース設計

MySQL 8.4 の InnoDB を使用する。テーブル・列・制約の正本は [初期マイグレーション](../db/migrations/000001_init_schema.up.sql)、自宅LANの初期値は [seed](../db/seeds/seed_home_lab.sql) にある。seed は新規環境に一度だけ適用する。IDは自動採番のため、管理APIで参照先を確認する。

|テーブル|用途と整合性|
|---|---|
|hypervisors|物理ホスト。参照中のホストは削除不可|
|networks|IPv4サブネット、Gateway、DNS配列、DHCP開始・終了|
|instances|クライアント生成UUID、ホスト名、配置先とトークンダイジェスト|
|network_interfaces|VMに属するNIC。MACは全体で一意、名前はVM内で一意|
|ip_addresses|ネットワーク内でIPv4が一意。interface_idがNULLなら予約、値があれば割り当て|
|ssh_keys|公開鍵。SSHワイヤ形式のSHA-256フィンガープリントで重複を検出|
|instance_ssh_keys|VMと公開鍵の多対多。参照中の公開鍵を削除すると409|
|cloud_configs|VMあたり1行。packagesはJSON配列、vendor_dataはNULLを許容|

IPv4はINT UNSIGNED、MACはBINARY(6)、トークンと鍵のハッシュはBINARY(32)。接続の都度タイムゾーンをUTCに設定する。NICとIPのネットワークの一致は複合外部キーで保証する。インスタンス削除時、関連するNIC・割り当て・設定・鍵との関連がCASCADEで消える。公開鍵と予約行は独立して保持される。

新規の専用テストDBでは管理者が golang-migrate の MySQL ドライバを使って up を適用し、seedを読み込む。既存metadata01では初期DDL・seedは適用済み。サーバー起動時の自動マイグレーションは行わず、アプリ用ユーザーの権限はSELECT、INSERT、UPDATE、DELETEに限定する。
