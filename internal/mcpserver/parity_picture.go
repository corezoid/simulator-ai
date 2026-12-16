package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/corezoid/simulator-ai/internal/publicapi"
)

// pictureNote tells the model which of an actor's two picture keys is its avatar: picture is the
// stored file the web app shows on the actor's card and node (simulator-ui-kit utils/pictureUrl),
// pictureObject only draws the actor as a picture of a size on a graph (sim-api e_form.ActorPicture).
var pictureNote = map[string]string{
	"picture":       "The actor's avatar: fileName of an image stored in the workspace (e.g. another actor's picture); \"\" removes it.",
	"pictureObject": "Not the avatar: draws the actor on a graph as {img, width, height, type}.",
}

// pictureObjectKeys are the keys of a pictureObject as legacy stores it (sim-api e_form.ActorPicture,
// pong schemas/graph/actorsGraph.js): img is required, the rest optional; file is an editor's
// temporary upload some stored objects still carry, so a copied pictureObject keeps it.
var pictureObjectKeys = map[string]bool{"img": true, "width": true, "height": true, "type": true, "file": true}

// pictureInline matches a picture that holds the image itself or a script rather than naming
// it: no reader shows it (a stored fileName, a /static path or an http(s) address are shown).
var pictureInline = regexp.MustCompile(`(?i)^\s*(?:data|blob|javascript|vbscript|file):`)

// imgAddress matches an img that is an address, not a stored fileName: legacy draws every img but a
// napkin's as /download/<img>, so such an img draws broken. A stored name may hold a colon
// (Ab12.png:large), hence no bare-scheme match.
var imgAddress = regexp.MustCompile(`(?i)^\s*(?:[a-z][a-z\d+.\-]*://|//|(?:data|blob|javascript|vbscript|file):)`)

var (
	errPictureName = errors.New("picture must be the fileName of an image stored in the workspace (as actor_get returns it), or \"\" to remove the avatar; for an image on the web use actor_picture_set_from_url, for bytes actor_picture_upload")
	errPictureObj  = errors.New("pictureObject is not the avatar: it draws the actor on a graph as {img, width, height, type}: img a stored fileName (type image) or a data:image URL (type napkin), width and height positive numbers; clearPictureObject removes it; to set the avatar send picture")
)

// pictureChecked refuses what the web apps would not show before actor/create or actor/update
// writes it: a picture that is blank or holds the image inline (data:, blob:…), and a
// pictureObject legacy draws broken — the avatar written into pictureObject.picture, an img that
// is an address, other keys or values of another type.
func pictureChecked(ctx context.Context, c *publicapi.Client, method string, args, _ map[string]json.RawMessage) (json.RawMessage, error) {
	if raw, ok := args["picture"]; ok {
		var name *string
		if json.Unmarshal(raw, &name) != nil || name == nil || pictureInline.MatchString(*name) ||
			(*name != "" && strings.TrimSpace(*name) == "") {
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
	var img, kind string
	if json.Unmarshal(obj["img"], &img) != nil || strings.TrimSpace(img) == "" {
		return false
	}
	if v, ok := obj["type"]; ok && json.Unmarshal(v, &kind) != nil {
		return false
	}
	switch kind {
	case "napkin":
		if !strings.HasPrefix(strings.ToLower(img), "data:image/") {
			return false
		}
	case "", "image":
		if imgAddress.MatchString(img) {
			return false
		}
	default:
		return false
	}
	return positiveSize(obj["width"]) && positiveSize(obj["height"])
}

// positiveSize accepts an absent size, or a positive number given as a number or a numeric string
// (legacy's settings form holds them as strings; sim-api e_form.DecodeActorPicture reads both).
func positiveSize(v json.RawMessage) bool {
	if v == nil {
		return true
	}
	var n float64
	if json.Unmarshal(v, &n) != nil {
		var text string
		if json.Unmarshal(v, &text) != nil {
			return false
		}
		var err error
		if n, err = strconv.ParseFloat(strings.TrimSpace(text), 64); err != nil {
			return false
		}
	}
	return string(v) != "null" && n > 0 && !math.IsInf(n, 0)
}
