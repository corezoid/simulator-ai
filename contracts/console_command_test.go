package contracts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestConsoleCommandSourcePin(t *testing.T) {
	raw, err := os.ReadFile("console-command-source.json")
	if err != nil {
		t.Fatal(err)
	}
	var source struct {
		Revision string `json:"revision"`
		Digest   string `json:"projectionSha256"`
		Methods  int    `json:"methods"`
	}
	if err = json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	if source.Revision != "5be878da11877a3579589b307c67a9adbd0828dd" || source.Digest != fmt.Sprintf("%x", sha256.Sum256(ConsoleCommandSource)) || source.Methods != 1 {
		t.Fatal("console command contract source pin drift")
	}
}

func TestConsoleCommandSchemas(t *testing.T) {
	input, output, err := ConsoleCommandSchemas()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(input)+string(output), "x-validation-rules") || strings.Contains(string(input), `"accId"`) {
		t.Fatal("schemas carry backend tags or the host workspace")
	}
	long := strings.Repeat("p", 256)
	for _, tc := range []struct {
		schema         []byte
		valid, invalid []string
	}{
		{input, []string{
			`{"parentActorId":"L","command":"open"}`,
			`{"parentActorId":"L","command":"close","userId":2417}`,
		}, []string{
			`{}`, `{"parentActorId":"L"}`, `{"command":"open"}`, `{"parentActorId":"","command":"open"}`,
			`{"parentActorId":"` + long + `","command":"open"}`, `{"parentActorId":"L","command":"focus"}`,
			`{"parentActorId":"L","command":"open","userId":0}`, `{"parentActorId":"L","command":"open","userId":"2417"}`,
			`{"parentActorId":"L","command":"open","userId":1.5}`, `{"parentActorId":"L","command":"open","accId":"foreign"}`,
		}},
		{output, []string{
			`{"commandId":"c","command":"open","userId":2417,"dialogId":"d","openTabs":0,"pending":true}`,
			`{"commandId":"c","command":"close","userId":2417,"pending":false}`,
		}, []string{`{}`, `{"commandId":"c","command":"open","userId":2417}`, `{"commandId":"c","command":"open","userId":"x","pending":false}`}},
	} {
		validator := compileSchema(t, tc.schema)
		for _, raw := range tc.valid {
			var value any
			if err = json.Unmarshal([]byte(raw), &value); err != nil {
				t.Fatal(err)
			}
			if err = validator.Validate(value); err != nil {
				t.Fatalf("%s: %v", raw, err)
			}
		}
		for _, raw := range tc.invalid {
			var value any
			if err = json.Unmarshal([]byte(raw), &value); err != nil {
				t.Fatal(err)
			}
			if validator.Validate(value) == nil {
				t.Fatalf("invalid value accepted: %s", raw)
			}
		}
	}
}

func TestConsoleCommandSchemasRefuseDrift(t *testing.T) {
	saved := ConsoleCommandSource
	t.Cleanup(func() { ConsoleCommandSource = saved })
	for _, edit := range []struct{ from, to string }{
		{`"name": "ai/console/command"`, `"name": "ai/console/send"`},
		{`"x-scope": "actors.management"`, `"x-scope": "actors.readonly"`},
		{`"x-audience": "public"`, `"x-audience": "private"`},
		{`"name": "userId"`, `"name": "personId"`},
		{`"name": "parentActorId",
          "required": true`, `"name": "parentActorId",
          "required": false`},
		{`"open",
              "close"`, `"open",
              "close",
              "focus"`},
		{`"minimum": 1`, `"minimum": 0`},
		{`"openTabs": {`, `"tabs": {`},
	} {
		if !strings.Contains(string(saved), edit.from) {
			t.Fatalf("projection lacks %s", edit.from)
		}
		ConsoleCommandSource = []byte(strings.Replace(string(saved), edit.from, edit.to, 1))
		if _, _, err := ConsoleCommandSchemas(); err == nil {
			t.Errorf("drift %s -> %s accepted", edit.from, edit.to)
		}
	}
}
