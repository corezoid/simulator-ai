package mcpserver

import (
	"github.com/corezoid/simulator-ai/internal/publicapi"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const (
	accessObject = `"objType":{"type":"string","enum":["actor","formTemplate","templateActors","account"]},"objId":{"type":"string","minLength":1,"maxLength":255},"currencyId":{"type":"integer","minimum":1}`
	privs        = `{"type":"object","properties":{"view":{"type":"boolean"},"modify":{"type":"boolean"},"remove":{"type":"boolean"},"sign":{"type":"boolean"},"ds":{"type":"boolean"},"execute":{"type":"boolean"}},"additionalProperties":false}`
	stageOrders  = `{"type":"object","properties":{"sign":{"type":"integer","minimum":1},"ds":{"type":"integer","minimum":1},"execute":{"type":"integer","minimum":1}},"additionalProperties":false}`
)

// addConsoleAccess registers one access tool per action across every object kind; their results
// are the backend's own JSON.
func addConsoleAccess(s *server.MCPServer, c *publicapi.Client) {
	addConsoleTool(s, rawOutput, "access_rules_get", "List who has access to an object: privileges (view, modify, remove, sign, ds, execute) and stage orders. objType actor (objId the actor id), formTemplate (the template itself, objId its id), templateActors (the default access to its actors) or account (objId the account name id, with currencyId).",
		`{"type":"object","properties":{`+accessObject+`},"required":["objType","objId"],"additionalProperties":false}`, false, c.AccessRules)
	addConsoleTool(s, rawOutput, "access_rules_save", "Share or unshare an object in one call. objType/objId as in access_rules_get. rules [{userId, privs, reactionOrders?}] grant or replace each subject's privileges (userId of a user, group or API user from users_search; view is added to any other privilege; all false removes it); sign asks to approve, execute to carry out, ds to sign legally; reactionOrders {sign, ds, execute} orders them (equal = in parallel). remove [userId] revokes. mode merge (default) keeps everyone not named; replace also revokes everyone not named, except whoever may modify or remove it, the system owner and public-link guests (name those in remove). A subject that no longer exists fails the call: repeat with filterIncorrect true (also skips unknown userIds). isNotify tells the subjects only: each changed actor's owner, if not you, still gets an Access changed e-mail and in-app notice. On a Graphs or Layers actor a change (revoke, replace too) also spreads in the background to a graph's layers and the actors placed on them, except sign/ds/execute, unless isRecursive false: follow skill simulator-ai-access first. dryRun true (actor only) changes nothing and answers a forecast: what would change, owners e-mailed, rights lowered, what is not reached. The workspace's Actor Bag graph/layers: notAllowed. A direct (p2p) chat holds two people with view: a person's rule for a third subject, or taking the peer's view, fails with notAllowed; an API key passes, so add nobody unless asked. Needs modify on the object.",
		`{"type":"object","properties":{`+accessObject+`,"rules":{"type":"array","maxItems":200,"items":{"type":"object","properties":{"userId":{"type":"integer","minimum":1},"privs":`+privs+`,"reactionOrders":`+stageOrders+`},"required":["userId","privs"],"additionalProperties":false}},"remove":{"type":"array","maxItems":200,"items":{"type":"integer","minimum":1}},"mode":{"type":"string","enum":["merge","replace"]},"isNotify":{"type":"boolean"},"isRecursive":{"type":"boolean"},"filterIncorrect":{"type":"boolean"},"dryRun":{"type":"boolean"}},"required":["objType","objId"],"additionalProperties":false}`, true, c.SaveAccessRules)
}

// rawOutput declares no output schema: the result is the backend's own JSON, passed through like a
// parity tool's.
var rawOutput mcp.ToolOption = func(*mcp.Tool) {}
