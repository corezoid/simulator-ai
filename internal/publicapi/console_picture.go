package publicapi

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// ActorPictureInput is legacy uploadActorPicture: an image's bytes (base64) to show as an actor's
// picture.
type ActorPictureInput struct {
	ActorID     string `json:"actorId"`
	FileName    string `json:"fileName"`
	Content     string `json:"content"`
	ContentType string `json:"contentType,omitempty"`
}

// ActorPicture names the uploaded file now set as the actor's picture.
type ActorPicture struct {
	ActorID string `json:"actorId"`
	Picture string `json:"picture"`
	FileID  int64  `json:"fileId"`
}

// pictureTypes are the image types the web app takes as a picture (simulator-ui-kit
// ACCEPTED_PICTURE_TYPES), by extension; SVG is refused there as a live document.
var pictureTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}

type pictureUpdate struct {
	AccID   string   `json:"accId"`
	ActorID string   `json:"actorId"`
	Picture string   `json:"picture"`
	Fields  []string `json:"fields"`
}

// UploadActorPicture stores the image through the upload route (not attached to anything) and sets
// its fileName as the actor's picture, which is what the web apps write.
func (c *Client) UploadActorPicture(ctx context.Context, in ActorPictureInput) (ActorPicture, error) {
	if e := consoleOnly(c); e != nil {
		return ActorPicture{}, e
	}
	if !validID(in.ActorID) {
		return ActorPicture{}, errors.New("actorId required")
	}
	kind, ok := pictureTypes[strings.ToLower(path.Ext(in.FileName))]
	if !ok {
		return ActorPicture{}, errors.New("fileName must name a .png, .jpg, .jpeg, .gif or .webp image")
	}
	if in.ContentType != "" && in.ContentType != kind {
		return ActorPicture{}, fmt.Errorf("contentType %q does not match %s: leave it out or send %s", in.ContentType, in.FileName, kind)
	}
	f, err := c.UploadAttachment(ctx, AttachmentUploadInput{FileName: in.FileName, Content: in.Content, ContentType: kind})
	if err != nil {
		return ActorPicture{}, err
	}
	if _, err = call[pictureUpdate, Actor](ctx, c, "actor/update", pictureUpdate{AccID: c.workspace(), ActorID: in.ActorID, Picture: f.FileName, Fields: []string{"id"}}); err != nil {
		return ActorPicture{}, fmt.Errorf("%w (the image was uploaded as %s, file %d, and is not set)", err, f.FileName, f.ID)
	}
	return ActorPicture{ActorID: in.ActorID, Picture: f.FileName, FileID: f.ID}, nil
}

// ActorPictureURLInput names an image on the web to show as an actor's picture.
type ActorPictureURLInput struct {
	ActorID string `json:"actorId"`
	URL     string `json:"url"`
}

type pictureFromURL struct {
	AccID   string `json:"accId"`
	ActorID string `json:"actorId"`
	URL     string `json:"url"`
}

// maxPictureURL is actor/picture/set_from_url's bound on url (sim-api validates max=2048).
const maxPictureURL = 2048

// SetActorPictureFromURL hands the address to actor/picture/set_from_url: sim-api downloads the
// image through its SSRF guard, checks its content is a png, jpeg, gif or webp image (up to 5 MiB),
// stores it as an upload of the workspace and sets it as the actor's picture, all on the server.
func (c *Client) SetActorPictureFromURL(ctx context.Context, in ActorPictureURLInput) (ActorPicture, error) {
	if e := consoleOnly(c); e != nil {
		return ActorPicture{}, e
	}
	if !validID(in.ActorID) {
		return ActorPicture{}, errors.New("actorId required")
	}
	raw := strings.TrimSpace(in.URL)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || len(raw) > maxPictureURL {
		return ActorPicture{}, errors.New("url must be an absolute http or https address of the image (at most 2048 characters)")
	}
	out, err := call[pictureFromURL, ActorPicture](ctx, c, "actor/picture/set_from_url", pictureFromURL{AccID: c.workspace(), ActorID: in.ActorID, URL: raw})
	if err != nil {
		return ActorPicture{}, err
	}
	if out.ActorID != in.ActorID || out.Picture == "" {
		return ActorPicture{}, errors.New("invalid actor/picture/set_from_url result: no picture for the actor sent")
	}
	return out, nil
}
