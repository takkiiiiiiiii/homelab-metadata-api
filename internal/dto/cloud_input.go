package dto

import (
	"bytes"
	"encoding/json"
	"errors"
)

// Presence matters for security-sensitive flags. A missing disable_root
// must not silently become an explicit false.
func (c *Cloud) UnmarshalJSON(b []byte) error {
	type fields Cloud
	var raw struct {
		*fields
		SSHPwauth     *bool `json:"ssh_pwauth"`
		DisableRoot   *bool `json:"disable_root"`
		SudoNopasswd  *bool `json:"sudo_nopasswd"`
		PackageUpdate *bool `json:"package_update"`
	}
	raw.fields = (*fields)(c)
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if e := dec.Decode(&raw); e != nil {
		return e
	}
	if raw.SSHPwauth == nil || raw.DisableRoot == nil || raw.SudoNopasswd == nil || raw.PackageUpdate == nil {
		return errors.New("missing cloud_config flag")
	}
	c.SSHPwauth = *raw.SSHPwauth
	c.DisableRoot = *raw.DisableRoot
	c.SudoNopasswd = *raw.SudoNopasswd
	c.PackageUpdate = *raw.PackageUpdate
	return nil
}
