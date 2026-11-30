package publicapi

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestSendConsoleCommandMapsRequestAndResult(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string {
		return `{"commandId":"cmd-1","command":"open","userId":2417,"dialogId":"dlg-1","openTabs":0,"pending":true,"future":"dropped"}`
	})
	got, err := c.SendConsoleCommand(context.Background(), ConsoleCommandInput{ParentActorID: "layer-1", Command: "open", UserID: 2417})
	if err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0].Method != "ai/console/command" {
		t.Fatalf("calls %v", *calls)
	}
	params := (*calls)[0].Params
	if len(params) != 4 || params["accId"] != "ws" || params["parentActorId"] != "layer-1" || params["command"] != "open" || params["userId"] != float64(2417) {
		t.Fatalf("params %v", params)
	}
	if got.CommandID != "cmd-1" || got.DialogID != "dlg-1" || got.OpenTabs == nil || *got.OpenTabs != 0 || !got.Pending || got.UserID != 2417 {
		t.Fatalf("result %+v", got)
	}
}

func TestSendConsoleCommandDefaultsToTheCaller(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string {
		return `{"commandId":"cmd-2","command":"close","userId":12,"pending":false}`
	})
	got, err := c.SendConsoleCommand(context.Background(), ConsoleCommandInput{ParentActorID: "sf-1", Command: "close"})
	if err != nil {
		t.Fatal(err)
	}
	if _, sent := (*calls)[0].Params["userId"]; sent {
		t.Fatal("userId sent without one asked: the backend defaults it to the caller")
	}
	if got.OpenTabs != nil || got.DialogID != "" || got.UserID != 12 {
		t.Fatalf("result %+v", got)
	}
}

func TestSendConsoleCommandRefusesBeforeCalling(t *testing.T) {
	c, calls := rpcBackend(t, func(string) string { return `{}` })
	for _, in := range []ConsoleCommandInput{
		{Command: "open"}, {ParentActorID: " ", Command: "open"}, {ParentActorID: strings.Repeat("p", 256), Command: "open"},
		{ParentActorID: "L", Command: "focus"}, {ParentActorID: "L", Command: ""}, {ParentActorID: "L", Command: "open", UserID: -1},
	} {
		if _, err := c.SendConsoleCommand(context.Background(), in); err == nil {
			t.Errorf("%+v accepted", in)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("calls %v", *calls)
	}
	for _, cfg := range []Config{
		{Origin: "http://127.0.0.1:1", Workspace: "ws", Profile: "console-full", APIKey: "k"},
		{Origin: "http://127.0.0.1:1", Workspace: "ws", Profile: "console-full", Authorization: "ApiKey k"},
	} {
		key, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = key.SendConsoleCommand(context.Background(), ConsoleCommandInput{ParentActorID: "L", Command: "open"}); !errors.Is(err, errConsoleCommandAPIKey) {
			t.Fatalf("an API key without userId: %v", err)
		}
	}
	read, err := New(Config{Origin: "http://127.0.0.1:1", Workspace: "ws", Profile: "graph-read", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = read.SendConsoleCommand(context.Background(), ConsoleCommandInput{ParentActorID: "L", Command: "open", UserID: 5}); err == nil {
		t.Fatal("sent outside the console profiles")
	}
}

func TestSendConsoleCommandChecksTheResult(t *testing.T) {
	for _, tc := range []struct{ answer, command string }{
		{`{"command":"open","userId":5,"dialogId":"d","pending":false}`, "open"},                 // no commandId
		{`{"commandId":"c","command":"close","userId":5,"pending":false}`, "open"},               // another command
		{`{"commandId":"c","command":"open","userId":5,"pending":false}`, "open"},                // open without its dialog
		{`{"commandId":"c","command":"open","userId":6,"dialogId":"d","pending":false}`, "open"}, // another person
	} {
		c, _ := rpcBackend(t, func(string) string { return tc.answer })
		if _, err := c.SendConsoleCommand(context.Background(), ConsoleCommandInput{ParentActorID: "L", Command: tc.command, UserID: 5}); err == nil {
			t.Errorf("%s accepted", tc.answer)
		}
	}
	c, _ := rpcBackend(t, func(string) string {
		return `"error":{"code":-32602,"message":"parentActorId is neither a layer nor a Smart Form","data":{"reason":"invalidParams"}}`
	})
	if _, err := c.SendConsoleCommand(context.Background(), ConsoleCommandInput{ParentActorID: "L", Command: "open", UserID: 5}); err == nil || !strings.Contains(err.Error(), "neither a layer nor a Smart Form") {
		t.Fatalf("backend refusal: %v", err)
	}
}
