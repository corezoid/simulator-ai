package contracts

import (
	"encoding/json"
	"errors"
)

// A dry run of access_rule/actor/share answers what the share would do and writes nothing
// (CE-16522). sim-api ignores a param it does not know, so a server without dryRun would make the
// share for real: the plugin sends a dry run only to a server whose live contract has it.
const (
	shareDryRunMethod = "access_rule/actor/share"
	shareDryRunParam  = "dryRun"
	shareDryRunScope  = "actors.management"
)

// CheckShareDryRun accepts a live public contract whose access_rule/actor/share is public, needs
// actors.management and takes a boolean dryRun.
func CheckShareDryRun(raw []byte) error {
	var doc Document
	if json.Unmarshal(raw, &doc) != nil {
		return errors.New("invalid public contract; no share sent")
	}
	for _, m := range doc.Methods {
		if m.Name != shareDryRunMethod || m.Audience != "public" || m.Scope != shareDryRunScope {
			continue
		}
		for _, p := range m.Params {
			if p.Name == shareDryRunParam && p.Schema["type"] == "boolean" {
				return nil
			}
		}
	}
	return errors.New("this server does not support dryRun on access_rule/actor/share yet; no share sent")
}
