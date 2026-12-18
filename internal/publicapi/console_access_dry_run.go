package publicapi

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/corezoid/simulator-ai/contracts"
)

// A dry run of access_rule/actor/share answers what the share would do and writes nothing
// (CE-16522). sim-api ignores a param it does not know, so a server without dryRun would make the
// share for real: the live public contract is checked before every dry run
// (contracts.CheckShareDryRun), and an answer without a forecast is reported as a share that may
// have been applied.
const shareDryRunParam = "dryRun"

// verifyShareDryRun refuses a server whose live contract has no dryRun on access_rule/actor/share.
func (c *Client) verifyShareDryRun(ctx context.Context) error {
	raw, err := c.fetchPublicContract(ctx, "share dry run", "no share sent")
	if err != nil {
		return err
	}
	return contracts.CheckShareDryRun(raw)
}

// withForecast passes a dry run's answer through when it carries the forecast. Without one the
// server did not treat the call as a dry run (a replica without dryRun behind the same origin).
func withForecast(result json.RawMessage) (json.RawMessage, error) {
	var answer struct {
		Forecast json.RawMessage `json:"forecast"`
	}
	if json.Unmarshal(result, &answer) != nil || len(answer.Forecast) == 0 || string(answer.Forecast) == "null" {
		return nil, errors.New("the server answered the dry run without a forecast: the share may have been applied, read access_rules_get before anything else")
	}
	return result, nil
}

// nothingToChange is a dry run's answer when the call would send no change at all (a replace that
// names everyone already there): the rules as read and nothingToChange, so it never reads as a
// forecast that went missing.
func nothingToChange(read json.RawMessage) (json.RawMessage, error) {
	answer := map[string]json.RawMessage{}
	if err := json.Unmarshal(read, &answer); err != nil {
		return nil, errors.New("invalid access rules answer")
	}
	answer["nothingToChange"] = json.RawMessage("true")
	return json.Marshal(answer)
}
