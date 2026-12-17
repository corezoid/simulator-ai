package mcpserver

// smartFormResourceTools are the console's tools on a Smart Form's resources file (what it uses from
// outside itself), its release archives and an install or upgrade from such an archive: one public
// method each, pinned by contracts.Resources.
var smartFormResourceTools = []parityTool{
	{Name: "smart_form_resources_check", Method: "application/resources/check", Description: "Check a CDU v2 Smart Form's resources file (actorId is the appId) against the workspace and its pages. " +
		"members [{key, role, ref, res, status, kind?, resolvedId?, recreatableFrom?, usedBy, counts}]: kind form, graph, smartForm or actor (a single actor's formId against the workspace's Graphs and Scripts system forms, not the role); status ok, staleId (gone by id, found by ref: write resolvedId back into the file), " +
		"missing (smart_form_resources_recreate from a release in recreatableFrom), noAccess or wrongKind. unlisted: what pages use by literal id that is no member; " +
		"expressions: $resources strings that will not resolve (partialExpression, invalidExpression, unknownKey, unresolved); numericIds: literal ids a key could replace; " +
		"each list at most 200 (truncated). env develop (default) or production; source checks a draft without storing it. Run it before a release. Needs Modify."},
	{Name: "smart_form_resources_resolve", Method: "application/resources/resolve", Description: "Resolve a Smart Form's $resources paths as page/render substitutes them (actorId is the appId): " +
		"values {path: id, ref or null} for every member key (an account template's numeric id, an actor's uuid), every key.ref, and each path asked in paths " +
		"(key.layers.<ref>: a layer, when the member's actor is a graph; key.actors.<ref>: an actor of a template member). null: it does not resolve. env and source as in smart_form_resources_check. Needs Modify."},
	{Name: "smart_form_resources_recreate", Method: "application/resources/recreate", Description: "Bring back deleted members of a Smart Form's resources file (keys; account templates and actors, not nested Smart Forms) " +
		"by importing them from the archive of one of its releases (releaseId from recreatableFrom of smart_form_resources_check; its archive must be ready). " +
		"Queues an import task: follow it with task_get. A template that still exists by ref is kept. The new entities get new ids: check then reports them staleId " +
		"with resolvedId, so update the file with those ids (pages keep working through the ref meanwhile). Touches no env, page or the file. Needs the import permission. Confirm with the user first."},
	{Name: "smart_form_release_archive_get", Method: "release/archive/get", Description: "Read the .graph archive built after a release of a CDU v2 Smart Form (actorId is the appId, releaseId from smart_form_releases_list): " +
		"state none, building (taskId), ready, failed (error; smart_form_release_archive_retry) or pruned (retention). Ready adds size, fileName (what smart_form_install and " +
		"smart_form_install_preview take in this workspace) and downloadUrl, which works without signing in: give it only to the user who asked, never write it into a page, " +
		"comment or file. A rollback release reports the archive of the release it restored (archiveReleaseId). Needs Modify."},
	{Name: "smart_form_release_archive_retry", Method: "release/archive/retry", Description: "Rebuild the failed archive of a Smart Form release (actorId is the appId) as the caller: answers state building with the new taskId; " +
		"follow it with smart_form_release_archive_get. Only a failed archive (else archiveNotFailed); a rollback release has none of its own (noOwnArchive: retry the release it restored); " +
		"a pruned release cannot be rebuilt (archivePruned)."},
	{Name: "smart_form_install_preview", Method: "application/install/preview", Description: "Say what smart_form_install would do with an uploaded .graph archive, changing nothing: fileName from graph_file_upload " +
		"(or a ready release archive's fileName in this workspace). Answers root {ref, title, cduVersion}, release {releaseNumber, title, description} of a release archive, " +
		"accounts, requires.corezoid, counts, size and items [{kind form|graph|smartForm|actor (an actor that is neither a graph nor a Smart Form, or a member actor missing from the archive), id, ref, title, role, memberKey, defaultStrategy, existing {id, title, noAccess}}] " +
		"(at most 500, truncated): existing is the entity of that ref already here. Several roots answer only candidates: pass one's ref as rootRef. " +
		"With actorId (an installed Smart Form) rootMatches says whether smart_form_upgrade fits. Needs the import permission."},
	{Name: "smart_form_install", Method: "application/install", Params: []string{"fileName", "rootRef", "members", "authorize", "ref", "title", "description", "sharedWith"},
		Require: []string{"fileName"}, Describe: map[string]string{"members": "Per entity of the archive that exists here by ref: {id or ref (in the archive), type form|actor, strategy reuse|replace|error}; " +
			"absent ones take the member's onInstall (reuse, or copy: a copy)"},
		Description: "Install a new Smart Form from an uploaded .graph archive, such as a release archive brought from another workspace, as a background import task: " +
			"fileName from graph_file_upload. Run smart_form_install_preview first and show the user what it holds and what exists here. ref (unique among Smart Forms) and title " +
			"name the new form, always created anew; its resources members and nested Smart Forms are matched by ref (by default reused if they exist, a member marked onInstall copy " +
			"is copied; members overrides per entity: ask the user). Each Smart Form of the archive that runs Corezoid gets a Corezoid project of its own. None of them may call the " +
			"API with the installer's session unless its archive ref is in authorize (the root too): only with the user's explicit yes. Follow the task with task_get; the form is " +
			"then found by ref (actor_by_ref_get). Needs the import permission. Confirm with the user first."},
	{Name: "smart_form_upgrade", Method: "application/upgrade", Destructive: true, Description: "PROVISIONAL (sim-api P5: its params may still change). Update an installed CDU v2 Smart Form (actorId) " +
		"in place from a newer .graph archive (fileName from graph_file_upload): the archive root's production env is synced into the form's develop env, file ids and history kept; " +
		"release it with smart_form_release once the import task (task_get) completes. Check first with smart_form_install_preview {fileName, actorId}: rootMatches. Members are matched " +
		"by ref: strategy update (overwrites the existing template's fields; pass it for the form's own members, as the editor does), reuse, replace (a copy) or error; an absent " +
		"member takes the install default (onInstall copy: a new, empty copy on every upgrade). dataPolicy keep or overwrite (required: ask the user) decides " +
		"whether update also overwrites the data of the actors of actors members. Nested Smart Forms missing here are not created: install them first. Refused for a CDU v1 form and one " +
		"managed by remote deploy. Name what changes and get the user's yes first."},
}
