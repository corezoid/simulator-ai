package contracts

import (
	"strings"
	"testing"
)

func TestCheckShareDryRun(t *testing.T) {
	const ok = `{"methods":[{"name":"access_rule/actor/share","x-audience":"public","x-scope":"actors.management","params":[{"name":"actorId","schema":{"type":"string"}},{"name":"dryRun","schema":{"type":"boolean"}}]}]}`
	if err := CheckShareDryRun([]byte(ok)); err != nil {
		t.Fatal(err)
	}
	for name, doc := range map[string]string{
		"no dryRun param":   strings.Replace(ok, `"dryRun"`, `"other"`, 1),
		"dryRun not a bool": strings.Replace(ok, `{"type":"boolean"}`, `{"type":"string"}`, 1),
		"private method":    strings.Replace(ok, `"public"`, `"private"`, 1),
		"another scope":     strings.Replace(ok, `"actors.management"`, `"actors.readonly"`, 1),
		"not a contract":    `<html>`,
	} {
		if err := CheckShareDryRun([]byte(doc)); err == nil || !strings.Contains(err.Error(), "no share sent") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
