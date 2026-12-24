package mcpserver

// marketTools are the console's tools on the graph templates Market, consumer side (sim-api CE-16500
// M6): browse a catalog, read a template, preview and install it, list the installed copies, update
// a Smart Form copy and rate one. One public method each, pinned by contracts.Market; publishing is
// not public and has no tool.
var marketTools = []parityTool{
	{Name: "market_access_get", Method: "market/access/get", Description: "Ask first: whether this environment has a graph templates Market and what the caller may do there. " +
		"state notConfigured (no Market: every other market_* tool is refused with marketNotConfigured; say so and stop), settingUp (lists answer empty), ready, " +
		"or ledgerOff (no statistics, rating refused). canInstall: the import permission market_install needs. sources: the catalogs the caller may browse, " +
		"local first, then linked environments; pass an id as source to the reads (default local). Only a signed-in person reads the Market: with an API key " +
		"(whoami credential apiKey) sources is empty, every list answers empty and installs are refused (marketPersonsOnly), so never report that as an empty " +
		"catalog: say this credential cannot use the Market and a person's login is needed."},
	{Name: "market_categories_list", Method: "market/category/list", Description: "List the categories of a Market catalog in the Market's order, " +
		"each with how many templates the caller can see (empty ones left out; at most 100, not paged). Pass an id as categoryId to market_templates_list / market_templates_count."},
	{Name: "market_templates_list", Method: "market/template/list", Description: "List Market templates, one page at a time: cards {ref, title, summary, kind smartForm|graph, publisher, version, " +
		"categories, counts (accountTemplates, actors, graphs, smartForms, processes), stats {installs, rating, ratings}}. Filters categoryId, kind, contains (every listed kind), " +
		"query (substring of title, summary, publisher, tags, ref); sort popular (default), trending, topRated, new. limit default 24 (max 60); while hasMore, pass nextCursor " +
		"as cursor with the same filter. No total here: market_templates_count. Installed copies are market_installed_list."},
	{Name: "market_templates_count", Method: "market/template/count", Description: "Count the Market templates matching the filter of market_templates_list (same meaning). " +
		"cap stops counting there: capped true then means more (say \"99+\" for cap 99)."},
	{Name: "market_template_get", Method: "market/template/get", Description: "Read one Market template by ref: the card plus description (Markdown), tags, requires " +
		"(corezoid: the install creates a Corezoid project), versions (newest first), contents of the version (what an install creates: account templates, actors, graphs " +
		"with layers, Smart Forms with pages, Corezoid processes), relations and detail (installs, star counts). version reads an older one. Unknown and hidden templates " +
		"both answer marketTemplateNotFound."},
	{Name: "market_installed_list", Method: "market/installed/list", Description: "List the Market templates installed in this workspace that the caller can view, newest first " +
		"(at most 500): {actorId (the copy's root Smart Form or graph), kind, title, source, templateRef, version, installedAt, installedBy, rating}. A version older than " +
		"the template's current one can be updated (market_upgrade, Smart Form copies only); actorId is what market_rate and market_upgrade take."},
	{Name: "market_install_preview", Method: "market/template/install/preview", Description: "Say what market_install of a template would create here, changing nothing: kind, " +
		"template {ref, version}, root {ref, title} (the new Smart Form or graph; ref is its ref in the archive), requires.corezoid, counts and items [{kind form|graph|smartForm|actor, " +
		"id, ref, title, defaultStrategy, existing}] (at most 500): existing is the entity of that ref already in this workspace. A member of market_install or " +
		"market_upgrade takes the item's id and ref with type form for kind form and type actor for every other kind. With actorId (an installed copy) it previews " +
		"that copy's update. Run it before market_install or market_upgrade and show the user what it holds and what exists here."},
	{Name: "market_install", Method: "market/template/install", Params: []string{"ref", "version", "source", "appRef", "title", "description", "sharedWith", "members", "authorize"},
		Describe: map[string]string{"members": "Per item of market_install_preview that exists here: {type form (kind form) or actor (any other kind), id, ref, " +
			"strategy reuse (keep the existing one)|replace (a copy beside it)|error}; absent items take their defaultStrategy"},
		Description: "Install a Market template into this workspace as one background import task; follow it with task_get until completed, then find the copy by ref " +
			"(actor_by_ref_get) or in market_installed_list. Always creates a new root Smart Form or graph named by appRef (unique among the workspace's Smart Forms) and " +
			"title; account templates and actors that exist here follow members (ask the user; else each item's defaultStrategy). A template that runs Corezoid gets a " +
			"Corezoid project of its own; none of its Smart Forms may call the API with the installer's session unless its archive ref is in authorize: root.ref and " +
			"the ref of each item of kind smartForm from market_install_preview, never appRef, and only with the user's explicit yes. Run market_install_preview " +
			"first. Needs canInstall (market_access_get). Confirm with the user first."},
	{Name: "market_upgrade", Method: "market/template/upgrade", Destructive: true, Description: "Update an installed copy of a Smart Form template (actorId from " +
		"market_installed_list) to another version of its template (default the current one) as one import task: follow it with task_get. The copy's pages and files are " +
		"replaced by the version's: the user's own edits of its pages are lost and files not in the version are deleted; title and ref stay. dataPolicy keep or overwrite " +
		"(required: ask the user) decides whether the copy's data is kept. members as in market_install, plus update (the account template takes the new definition). " +
		"A graph copy cannot be updated (marketUpgradeNotSupported): install the new version with reuse instead. Run market_install_preview with actorId first, name what " +
		"changes and get the user's yes."},
	{Name: "market_rate", Method: "market/template/rate", Idempotent: true, Description: "Rate the template of an installed copy (actorId from market_installed_list) with 1-5 " +
		"stars, for the person who installed it: anyone else is refused (marketNotInstaller), as are API keys and guests. Rating again replaces the rating (at most 10 " +
		"changes per copy). Answers the stars and the template's rating and ratings after it. Only when the user asks to rate; never rate on your own."},
}
