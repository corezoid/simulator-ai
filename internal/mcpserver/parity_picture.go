package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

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

// pictureAddress matches a picture that is not a stored file name: an address or inline image data
// (https:, //, data:, blob:, javascript: …). Legacy shows an actor's avatar as
// /api/1.0/download/<picture> whatever it holds (pong-front-end graphHelpers.makeActorPictureBase,
// ActorCardView), so on its graph and card such a picture is a broken image; an image on the web
// becomes a stored file with actor_picture_set_from_url.
var pictureAddress = regexp.MustCompile(`(?i)^(?:[a-z][a-z\d+.\-]*://|//|(?:data|blob|javascript|vbscript|file):)`)

// pictureNotName matches what no stored file name holds anywhere: markup or quotes (an inline <svg>).
var pictureNotName = regexp.MustCompile(`[<>"` + "`" + `]`)

// pictureStemNotName matches what the generated part of a stored name (before its last dot) never
// holds: white space of any script or an apostrophe (raw text). The extension after the last dot is
// the uploaded file's own (pong path.extname, sim-api filepath.Ext) and may hold them.
var pictureStemNotName = regexp.MustCompile(`[\s\p{Z}']`)

// maxPictureName bounds a picture: a stored name is a random id of a couple of hundred characters at
// most; raw base64 image bytes are thousands.
const maxPictureName = 1024

// imgAddress matches an img that is not a stored fileName: an address, or a root path. Legacy draws
// every img but a napkin's as /download/<img>, so such an img draws broken. A stored name may hold
// a colon (Ab12.png:large), hence no bare-scheme match.
var imgAddress = regexp.MustCompile(`(?i)^(?:[a-z][a-z\d+.\-]*://|/|(?:data|blob|javascript|vbscript|file):)`)

var (
	errPictureName = errors.New("picture must be the fileName of an image stored in the workspace (as actor_get returns it), or \"\" to remove the avatar; an image on the web or in a file becomes one with actor_picture_set_from_url or actor_picture_upload (console-full tools)")
	errPictureObj  = errors.New("pictureObject is not the avatar: it draws the actor on a graph as {img, width, height, type}: img a stored fileName (type image) or a data:image URL (type napkin), width and height positive numbers; clearPictureObject removes it; to set the avatar send picture")
)

// pictureChecked refuses what the web apps would not show before actor/create or actor/update
// writes it: a picture that is not a stored file name (an address, inline image data, markup,
// blank or padded), and a pictureObject legacy draws broken — the avatar written into
// pictureObject.picture, an img that is an address, other keys or values of another type.
func pictureChecked(ctx context.Context, c *publicapi.Client, method string, args, _ map[string]json.RawMessage) (json.RawMessage, error) {
	if raw, ok := args["picture"]; ok {
		var name *string
		if json.Unmarshal(raw, &name) != nil || name == nil || !storedPictureName(*name) {
			return nil, errPictureName
		}
	}
	if raw, ok := args["pictureObject"]; ok && !drawablePicture(raw) {
		return nil, errPictureObj
	}
	return c.Pass(ctx, method, args)
}

// storedPictureName says whether picture can be a file name the workspace stores (a random id or a
// dated path, with an extension or none), a /static/ path the platform serves (the new web app and
// the legacy graph node show it; the legacy card still builds /download/<picture>), or "" (no avatar).
func storedPictureName(picture string) bool {
	if picture == "" {
		return true
	}
	if strings.HasPrefix(picture, "/") && !strings.HasPrefix(picture, "/static/") {
		return false
	}
	return !pictureAddress.MatchString(picture) && storedName(picture)
}

// storedName says whether a picture or img can be a name the workspace stores: at most
// maxPictureName long, unpadded, no markup, no blank or apostrophe before the extension.
func storedName(name string) bool {
	if len(name) > maxPictureName || strings.TrimFunc(name, unicode.IsSpace) != name ||
		pictureNotName.MatchString(name) {
		return false
	}
	stem := name
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		stem = name[:i]
	}
	return !pictureStemNotName.MatchString(stem)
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
	if json.Unmarshal(obj["img"], &img) != nil || img == "" || strings.TrimFunc(img, unicode.IsSpace) != img {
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
		if imgAddress.MatchString(img) || !storedName(img) {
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
