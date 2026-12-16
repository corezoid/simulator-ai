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

// pictureScheme matches a picture that is a URL rather than a stored fileName (a scheme or //).
var pictureScheme = regexp.MustCompile(`(?i)^(?:[a-z][a-z\d+\-.]*:|//)`)

var (
	errPictureName = errors.New("picture must be the fileName of an image stored in the workspace (as actor_get returns it), or \"\" to remove the avatar; for an image on the web use actor_picture_set_from_url, for bytes actor_picture_upload")
	errPictureObj  = errors.New("pictureObject is not the avatar: it draws the actor on a graph and takes only img (a stored fileName, required), width, height and type; to set the avatar send picture")
)

// pictureChecked refuses what the web apps would not show before actor/create or actor/update
// writes it: a picture that is a URL (data:, blob:, http…) and a pictureObject without img or
// with other keys (the avatar written into pictureObject.picture, which no reader draws).
func pictureChecked(ctx context.Context, c *publicapi.Client, method string, args, _ map[string]json.RawMessage) (json.RawMessage, error) {
	if raw, ok := args["picture"]; ok {
		var name string
		if json.Unmarshal(raw, &name) != nil || pictureScheme.MatchString(name) {
			return nil, errPictureName
		}
	}
	if raw, ok := args["pictureObject"]; ok {
		var obj map[string]json.RawMessage
		if json.Unmarshal(raw, &obj) != nil || obj == nil {
			return nil, errPictureObj
		}
		var img string
		if json.Unmarshal(obj["img"], &img) != nil || img == "" {
			return nil, errPictureObj
		}
		for k := range obj {
			if !pictureObjectKeys[k] {
				return nil, errPictureObj
			}
		}
	}
	return c.Pass(ctx, method, args)
}
