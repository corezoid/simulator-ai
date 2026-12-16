package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
)

// The avatar is picture: actor_update sends it as given (a stored fileName, or "" to remove it).
func TestActorPictureWritten(t *testing.T) {
	for _, tc := range []struct{ tool, args, wire string }{
		{"actor_update", `{"actorId":"a1","picture":"2026/12/ab12/logo.png"}`, `"picture":"2026/12/ab12/logo.png"`},
		{"actor_update", `{"actorId":"a1","picture":""}`, `"picture":""`},
		{"actor_update", `{"actorId":"a1","picture":"/static/connectors/stripe.png"}`, `"picture":"/static/connectors/stripe.png"`},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"f.png","width":100,"height":80,"type":"image"}}`, `"pictureObject":{"height":80,"img":"f.png","type":"image","width":100}`},
		{"actor_create", `{"formId":5,"title":"T","picture":"f.png"}`, `"picture":"f.png"`},
		// Another actor's avatar copied as it is stored: a random id with no extension, and a name
		// whose extension holds a colon, as legacy stores some.
		{"actor_update", `{"actorId":"a1","picture":"cW7oeeyb3IhPBMMZdFqnB6Xg"}`, `"picture":"cW7oeeyb3IhPBMMZdFqnB6Xg"`},
		{"actor_update", `{"actorId":"a1","picture":"Ab12cd.png:large"}`, `"picture":"Ab12cd.png:large"`},
		{"actor_update", `{"actorId":"a1","picture":"Ab12cd. Smith photo"}`, `"picture":"Ab12cd. Smith photo"`},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"data:image/png;base64,AAAA","type":"napkin"}}`, `"type":"napkin"`},
		// A pictureObject copied from another actor as legacy stores it: sizes as strings, the
		// editor's file beside img.
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"f.png","width":"120","height":80,"file":"x"}}`, `"width":"120"`},
		// The avatar written into pictureObject is removed, as no tool could before.
		{"actor_update", `{"actorId":"a1","clearPictureObject":true,"picture":"f.png"}`, `"clearPictureObject":true`},
	} {
		t.Run(tc.args, func(t *testing.T) {
			send, calls := consoleServer(t, nil)
			reply := send(`"method":"tools/call","params":{"name":"` + tc.tool + `","arguments":` + tc.args + `}`)
			if strings.Contains(reply, `"isError":true`) || len(*calls) != 1 {
				t.Fatal(reply)
			}
			wire, _ := json.Marshal((*calls)[0].Params)
			if !strings.Contains(string(wire), tc.wire) {
				t.Fatalf("request %s lacks %s", wire, tc.wire)
			}
		})
	}
}

// What no app shows is refused before the call: a picture that is not a string or holds the image
// inline, and the avatar written into pictureObject (no img, other keys or values of another type).
func TestActorPictureRefused(t *testing.T) {
	for _, tc := range []struct{ tool, args, says string }{
		{"actor_update", `{"actorId":"a1","picture":"data:image/png;base64,AAAA"}`, "actor_picture_upload"},
		{"actor_update", `{"actorId":"a1","picture":" JavaScript:alert(1)"}`, "actor_picture_set_from_url"},
		// Legacy shows an avatar as /download/<picture>: an address there is a broken image.
		{"actor_update", `{"actorId":"a1","picture":"https://cdn.example.com/logo.png"}`, "actor_picture_set_from_url"},
		{"actor_update", `{"actorId":"a1","picture":"//cdn.example.com/logo.png"}`, "console-full tools"},
		{"actor_update", `{"actorId":"a1","picture":"/uploads/logo.png"}`, "stored in the workspace"},
		{"actor_update", `{"actorId":"a1","picture":"<svg xmlns='http://www.w3.org/2000/svg'/>"}`, "stored in the workspace"},
		{"actor_update", `{"actorId":"a1","picture":"` + strings.Repeat("iVBORw0KGgo", 100) + `"}`, "stored in the workspace"},
		{"actor_update", `{"actorId":"a1","picture":"f.png "}`, "stored in the workspace"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"/static/x.png"}}`, "a stored fileName (type image)"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":" f.png"}}`, "a stored fileName (type image)"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"f.png","height":null}}`, "positive numbers"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"f.png","type":"avatar"}}`, "type napkin"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"https://cdn.example.com/a.png"}}`, "a stored fileName (type image)"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"//cdn.example.com/a.png","type":"image"}}`, "a stored fileName (type image)"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"data:image/png;base64,AAAA"}}`, "a stored fileName (type image)"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"f.png","type":"napkin"}}`, "data:image URL (type napkin)"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"f.png","width":0}}`, "positive numbers"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"f.png","height":"tall"}}`, "positive numbers"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"  "}}`, "clearPictureObject removes it"},
		{"actor_update", `{"actorId":"a1","picture":"   "}`, "stored in the workspace"},
		{"actor_update", `{"actorId":"a1","pictureObject":{}}`, "clearPictureObject removes it"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"picture":"f.png"}}`, "to set the avatar send picture"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"f.png","picture":"f.png"}}`, "to set the avatar send picture"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":""}}`, "img"},
		{"actor_create", `{"formId":5,"title":"T","pictureObject":{"picture":"f.png"}}`, "to set the avatar send picture"},
		{"actor_create", `{"formId":5,"title":"T","picture":"blob:x"}`, "stored in the workspace"},
		{"actor_update", `{"actorId":"a1","picture":"Ab12\u00a0cd.png"}`, "stored in the workspace"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"<svg/>","type":"image"}}`, "a stored fileName (type image)"},
		{"actor_update", `{"actorId":"a1","pictureObject":{"img":"` + strings.Repeat("iVBORw0KGgo", 100) + `"}}`, "a stored fileName (type image)"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			send, calls := consoleServer(t, nil)
			reply := send(`"method":"tools/call","params":{"name":"` + tc.tool + `","arguments":` + tc.args + `}`)
			if !strings.Contains(reply, `"isError":true`) || !strings.Contains(reply, tc.says) || len(*calls) != 0 {
				t.Fatalf("%s: %d calls, reply %s", tc.args, len(*calls), reply)
			}
		})
	}
}

// The model reads which key is the avatar from the tool schema itself.
func TestActorPictureDescribed(t *testing.T) {
	send, _ := consoleServer(t, nil)
	list := send(`"method":"tools/list","params":{}`)
	var r struct {
		Result struct {
			Tools []struct {
				Name   string `json:"name"`
				Schema struct {
					Properties map[string]struct {
						Description string `json:"description"`
					} `json:"properties"`
				} `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(list), &r); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, tool := range r.Result.Tools {
		if tool.Name != "actor_update" && tool.Name != "actor_create" {
			continue
		}
		seen++
		p := tool.Schema.Properties
		if !strings.HasPrefix(p["picture"].Description, "The actor's avatar") || !strings.HasPrefix(p["pictureObject"].Description, "Not the avatar") {
			t.Fatalf("%s picture params: %+v", tool.Name, p)
		}
	}
	if seen != 2 {
		t.Fatal("actor_create and actor_update not listed")
	}
}
