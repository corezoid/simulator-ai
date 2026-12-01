package publicapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/corezoid/simulator-ai/contracts"
)

// The image is uploaded attached to nothing, then its fileName becomes the actor's picture.
func TestUploadActorPicture(t *testing.T) {
	var steps []string
	var update map[string]any
	fail := false
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/2.0/rest/upload" {
			_ = r.ParseMultipartForm(1 << 20)
			_, h, _ := r.FormFile("file")
			steps = append(steps, "upload actorId="+r.FormValue("actorId")+" "+h.Header.Get("Content-Type"))
			fmt.Fprint(w, `{"id":7,"title":"face.png","type":"image/png","size":3,"fileName":"2026/11/face-k1.png"}`)
			return
		}
		var q struct {
			ID     string         `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		steps, update = append(steps, q.Method), q.Params
		if fail {
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"error":{"code":1,"message":"no modify","data":{"reason":"accessDenied"}}}`, q.ID)
			return
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":{"id":"a1"}}`, q.ID)
	}))
	defer api.Close()
	c, _ := New(Config{Origin: api.URL, Workspace: "ws", Profile: "console", Authorization: "Simulator run"})
	p, err := c.UploadActorPicture(context.Background(), ActorPictureInput{ActorID: "a1", FileName: "face.png", Content: "AQID"})
	if err != nil || p != (ActorPicture{ActorID: "a1", Picture: "2026/11/face-k1.png", FileID: 7}) {
		t.Fatal(p, err)
	}
	if strings.Join(steps, ",") != "upload actorId= image/png,actor/update" || update["picture"] != "2026/11/face-k1.png" || update["actorId"] != "a1" {
		t.Fatal(steps, update)
	}
	fail = true
	if _, err = c.UploadActorPicture(context.Background(), ActorPictureInput{ActorID: "a1", FileName: "face.png", Content: "AQID"}); err == nil || !strings.Contains(err.Error(), "uploaded as 2026/11/face-k1.png, file 7, and is not set") {
		t.Fatal("a refused update must name the uploaded file:", err)
	}
	steps = nil
	for _, in := range []ActorPictureInput{{ActorID: "a1", FileName: "notes.txt", Content: "AQID"}, {ActorID: "a1", FileName: "logo.svg", Content: "AQID"},
		{ActorID: "a1", FileName: "face.png", Content: "AQID", ContentType: "image/jpeg"}} {
		if _, err = c.UploadActorPicture(context.Background(), in); err == nil || len(steps) != 0 {
			t.Fatal("refused picture reached the API:", in, steps, err)
		}
	}
}

// actor_picture_set_from_url hands the address to sim-api, which downloads, checks, stores and sets
// the picture; the plugin never fetches it. Its wire keys are the pinned contract's.
func TestSetActorPictureFromURL(t *testing.T) {
	var calls []map[string]any
	var methods []string
	// Answers that are not the picture set for the actor asked for.
	odd := map[string]string{"https://example.com/empty.png": `{}`,
		"https://example.com/other.png": `{"actorId":"a2","picture":"2026/11/x.png","fileId":1}`}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID     string         `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		methods, calls = append(methods, r.URL.Path+" "+q.Method), append(calls, q.Params)
		if answer, ok := odd[q.Params["url"].(string)]; ok {
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":%s}`, q.ID, answer)
			return
		}
		if q.Params["url"] == "https://example.com/missing.png" {
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"error":{"code":1,"message":"entity not found: image at url (answered 404)","data":{"reason":"notFound"}}}`, q.ID)
			return
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":{"actorId":"a1","picture":"2026/11/logo-k1.png","fileId":9}}`, q.ID)
	}))
	defer api.Close()
	c, _ := New(Config{Origin: api.URL, Workspace: "ws", Profile: "console", Authorization: "Simulator run"})
	p, err := c.SetActorPictureFromURL(context.Background(), ActorPictureURLInput{ActorID: "a1", URL: " https://example.com/brand/logo.png "})
	if err != nil || p != (ActorPicture{ActorID: "a1", Picture: "2026/11/logo-k1.png", FileID: 9}) {
		t.Fatal(p, err)
	}
	if strings.Join(methods, ",") != "/api/2.0/rpc actor/picture/set_from_url" || calls[0]["url"] != "https://example.com/brand/logo.png" ||
		calls[0]["actorId"] != "a1" || calls[0]["accId"] != "ws" || len(calls[0]) != 3 {
		t.Fatal(methods, calls)
	}
	schema, err := contracts.ParityInputSchema("actor/picture/set_from_url")
	if err != nil {
		t.Fatal(err)
	}
	var pin struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	if err = json.Unmarshal(schema, &pin); err != nil {
		t.Fatal(err)
	}
	for key := range calls[0] {
		if _, ok := pin.Properties[key]; !ok && key != "accId" {
			t.Errorf("the call sends %s, which the pinned contract does not declare", key)
		}
	}
	if strings.Join(pin.Required, ",") != "actorId,url" {
		t.Errorf("pinned required params: %v", pin.Required)
	}
	if _, err = c.SetActorPictureFromURL(context.Background(), ActorPictureURLInput{ActorID: "a1", URL: "https://example.com/missing.png"}); err == nil || !strings.Contains(err.Error(), "answered 404") {
		t.Fatal("a refused download must reach the agent:", err)
	}
	for url := range odd {
		if p, err = c.SetActorPictureFromURL(context.Background(), ActorPictureURLInput{ActorID: "a1", URL: url}); err == nil {
			t.Fatal("an answer without the actor's picture accepted:", url, p)
		}
	}
	methods = nil
	for _, in := range []ActorPictureURLInput{{ActorID: "a1", URL: "logo.png"}, {ActorID: "a1", URL: "ftp://example.com/logo.png"},
		{ActorID: "", URL: "https://example.com/logo.png"}, {ActorID: "a1", URL: "https://example.com/" + strings.Repeat("a", 2048)}} {
		if _, err = c.SetActorPictureFromURL(context.Background(), in); err == nil || len(methods) != 0 {
			t.Fatal("a refused address reached the API:", in, methods, err)
		}
	}
}
