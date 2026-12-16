package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/corezoid/simulator-ai/internal/publicapi"
)

// pictureNote tells the model which of an actor's two picture keys is its avatar: picture is the
// stored file the web app shows on the actor's card and node (simulator-ui-kit utils/pictureUrl),
// pictureObject only draws the actor as a picture of a size on a graph (sim-api e_form.ActorPicture).
var pictureNote = map[string]string{
	"picture":       "The actor's avatar: fileName of an image stored in the workspace (e.g. another actor's picture); \"\" removes it.",
	"pictureObject": "Not the avatar: draws the actor on a graph as {img, width, height, type}.",
}

// pictureObjectKeys are the keys of a drawable pictureObject (sim-api e_form.ActorPicture, pong
// schemas/graph/actorsGraph.js): img is required by legacy, the rest are optional.
var pictureObjectKeys = map[string]bool{"img": true, "width": true, "height": true, "type": true}

// pictureObjectTypes are the kinds legacy draws: an uploaded image, or a napkin drawing whose img
// is its data: URL (pong-front-end PICTURE_TYPES).
var pictureObjectTypes = map[string]bool{"image": true, "napkin": true}

// pictureInline matches a picture that holds the image itself or a script rather than naming
// it: no reader shows it (a stored fileName, a /static path or an http(s) address are shown).
var pictureInline = regexp.MustCompile(`(?i)^\s*(?:data|blob|javascript|vbscript|file):`)

var (
	errPictureName = errors.New("picture must be the fileName of an image stored in the workspace (as actor_get returns it), or \"\" to remove the avatar; for an image on the web use actor_picture_set_from_url, for bytes actor_picture_upload")
	errPictureObj  = errors.New("pictureObject is not the avatar: it draws the actor on a graph and takes only img (a stored fileName, required), width and height (numbers) and type (image or napkin); clearPictureObject removes it; to set the avatar send picture")
)

// pictureChecked refuses what the web apps would not show before actor/create or actor/update
// writes it: a picture that is not a string or holds the image inline (data:, blob:…), and a
// pictureObject without img, with other keys or with values of another type (the avatar written
// into pictureObject.picture, which no reader draws and legacy draws broken).
func pictureChecked(ctx context.Context, c *publicapi.Client, method string, args, _ map[string]json.RawMessage) (json.RawMessage, error) {
	if raw, ok := args["picture"]; ok {
		var name *string
		if json.Unmarshal(raw, &name) != nil || name == nil || pictureInline.MatchString(*name) {
			return nil, errPictureName
		}
	}
	if raw, ok := args["pictureObject"]; ok && !drawablePicture(raw) {
		return nil, errPictureObj
	}
	return c.Pass(ctx, method, args)
}

// drawablePicture says whether a pictureObject is one legacy and the graph editor draw.
func drawablePicture(raw json.RawMessage) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return false
	}
	for k := range obj {
		if !pictureObjectKeys[k] {
			return false
		}
	}
	var img string
	if json.Unmarshal(obj["img"], &img) != nil || img == "" {
		return false
	}
	for _, k := range []string{"width", "height"} {
		var n float64
		if v, ok := obj[k]; ok && (json.Unmarshal(v, &n) != nil || string(v) == "null") {
			return false
		}
	}
	var kind string
	if v, ok := obj["type"]; ok && (json.Unmarshal(v, &kind) != nil || !pictureObjectTypes[kind]) {
		return false
	}
	return true
}
