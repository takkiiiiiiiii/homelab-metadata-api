# APIの利用

Management APIはBearer認証を要求する。利用できる操作とJSON項目は [OpenAPI](../api/openapi.yaml) に定義している。以下はローカルのテスト用サーバーに対する例。管理トークンは環境変数に設定し、curlとjqを使用する。

```sh
base=http://127.0.0.1:8080
curl -fsS "$base/readyz"
curl -fsS -H "Authorization: Bearer $MANAGEMENT_API_TOKEN" "$base/api/v1/networks/1/ip-addresses"

key_id=$(jq -n --arg pub "$(cat ~/.ssh/id_ed25519.pub)" '{name:"operator", public_key:$pub}' |
  curl -fsS -H "Authorization: Bearer $MANAGEMENT_API_TOKEN" -H 'Content-Type: application/json' \
    --data-binary @- "$base/api/v1/ssh-keys" | jq -er .id)
id=$(uuidgen | tr A-Z a-z)
token=$(openssl rand -hex 32)
jq -n --arg token "$token" --argjson key "$key_id" '{
  hostname:"dns01", hypervisor_id:1, role:"dns", environment:"home",
  metadata_token:$token, network_interfaces:[{name:"nic0", network_id:1,
  mac_address:"52:54:00:00:01:01", ip_addresses:["192.168.100.11"]}],
  ssh_key_ids:[$key], cloud_config:{username:"yudai", timezone:"Asia/Tokyo",
  ssh_pwauth:false, disable_root:true, sudo_nopasswd:true, package_update:true,
  packages:["bind9"], vendor_data:null}}' |
  curl -fsS -X PUT -H "Authorization: Bearer $MANAGEMENT_API_TOKEN" \
    -H 'Content-Type: application/json' --data-binary @- "$base/api/v1/instances/$id"

curl -fsS "$base/nocloud/$id/$token/network-config"
```

同じUUIDとトークン・本文でPUTを再送すると200。初回は201。トークンの形式はURL-safeな英数字・アンダースコア・ハイフン32〜128文字で、クライアントが安全な乱数から生成する。管理レスポンスにはトークンやハッシュを含めない。複数IPを指定でき、MACアドレスは正規化される。IP競合は409、DHCPなどの割り当てポリシー違反は422。予約行のinterface_idはnullとなる。

SMBIOSのserialに `ds=nocloud;s=http://192.168.100.15:8080/nocloud/<uuid>/<token>/` を指定する。末尾スラッシュを含める。Seedの認証失敗・未知のUUIDは404、未設定のvendor-dataは空の200で返る。VMを削除後にメタデータを削除する。削除済みUUIDに対する再試行も204となる。

```sh
curl -fsS -X DELETE -H "Authorization: Bearer $MANAGEMENT_API_TOKEN" "$base/api/v1/instances/$id"
```

## 保存済みNICの扱い

管理APIのGET（一覧・単体）は保存済みの全NICを返す。PUTはNICをちょうど1件指定し、0件または複数件では400となる。認証済みのNoCloud `network-config` はNICが1件のときに生成する。0件または複数件ではHTTP 422、text/plain、Cache-Control: no-storeでエラーを返す。運用者は管理APIのGETでNICを確認し、MVPで配信する場合は正しい1件を選んでPUTする。ほかのSeedファイルの取得にはこの件数制約は適用されない。
