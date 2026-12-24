package mcpserver

import (
	"slices"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// The console tools come in groups, so the Hermes relay can hand a run the core and only the
// domains its request needs (every schema rides in the model context on every step). Each tool of
// tools/list carries _meta {"simulator-ai/groups": [...]}; a tool may sit in several groups, and
// core is in every run. A group together with core is enough for its domain's skill.

// groupsMeta is the _meta key the relay filters on.
const groupsMeta = "simulator-ai/groups"

// consoleGroups lists each group's tools. core is the minimum of any request: read an actor or a
// template, find one, create or change one, comment, find a person, read a file, run a saved skill,
// link what was made. graph builds and reads a layer; graph_extra holds the graph tools a run rarely
// needs (holes, pencil drawings, opening a node, layer settings, the prune, compact and group layout engines), split
// out when graph_build would have taken graph past maxGroupBytes. A new group name needs sim-api's
// router and the Hermes relay to know it.
var consoleGroups = map[string][]string{
	"core": {"actor_get", "actors_search", "actor_by_ref_get", "actor_create", "actor_update", "form_get", "forms_list", "forms_count",
		"users_search", "reactions_list", "reaction_create", "attachment_read", "skills_find", "skill_get", "build_link",
		// The person's own memory: "remember that I…" can come with any request.
		"memory_get", "memory_save",
		// What the workspace is made of, and everything about one actor in one call.
		"ontology_get", "entity_context_get"},
	"graph": {"actors_create", "actor_delete", "actor_status_update", "actor_system_get",
		"graph_get", "graph_list", "flowchart_blocks_list", "flowchart_layout", "graph_build", "graph_build_delete", "edge_types_list",
		"edge_create", "edges_create", "edge_get", "edge_update", "edge_delete", "edge_endpoints_update", "edge_exist", "edges_by_nodes_delete",
		"layer_create", "layer_get", "layer_placements_create", "layer_positions_update", "layer_viewport",
		"layer_placements_list", "layer_placements_all", "layer_placements_manage", "layer_actors_search", "layer_actors_move",
		"layer_clean", "layer_skeleton_get", "layer_stats_get", "layer_edges_list",
		"layer_element_exist", "layer_edge_settings_save", "hole_close",
		// Knowledge into the graph: actors, edges, accounts and postings by keys, with a strict dry run.
		"ontology_apply",
		// A layer summarised in one call: structure, key fields, balances, transfers.
		"layer_digest"},
	// layer_stats_get is in graph too: a large build is verified by its counts.
	"graph_extra": {"hole_conditions_get", "hole_reopen", "edge_hole_close", "edge_hole_reopen", "layer_draw",
		"layer_node_expand", "layer_settings_update", "layer_stats_get", "layer_compact", "layer_layout", "layer_layout_revert", "layer_prune_long_edges",
		"layer_collapse_get", "layer_collapse_count", "layer_collapse_update",
		// The whole layer in numbers: distributions with crossfilter, the placements passing field conditions, and what left it.
		"layer_histogram_get", "layer_filter_match", "layer_timeline_get"},
	// flowchart checks a layer's flowcharts and reads what the check goes with. No request's group: a long
	// task's kind asks for it (sim-api's relay knows the name), and with core it writes nothing on a layer.
	"flowchart": {"flowchart_check", "layer_get", "layer_edges_list", "layer_stats_get", "flowchart_blocks_list"},
	"smart_forms": {"smart_form_components", "smart_form_create", "smart_form_data_form_create", "smart_form_files_get",
		"smart_form_files_update", "smart_form_files_create", "smart_form_folders_create", "smart_form_release", "smart_form_release_get",
		"smart_form_releases_list", "smart_form_release_diff", "smart_form_release_rollback", "smart_form_file_versions_list",
		"smart_form_file_version_get", "smart_form_file_rollback", "smart_form_trash_list", "smart_form_trash_restore",
		"smart_form_page_render", "smart_form_page_submit", "corezoid_project_create", "corezoid_project_get",
		"smart_form_page_patch", "smart_form_reference_grep", "smart_form_reference_read"},
	"forms": {"form_create", "form_update", "form_fields_patch", "form_delete", "form_status_update", "forms_tree_get", "form_linked_get",
		"form_accounts_list", "form_account_create", "form_account_delete", "actors_filter", "actors_filter_count",
		"saved_view_create", "saved_views_find", "saved_view_run", "transfer_form_fields_create"},
	// finance is the everyday money of a request: an actor's accounts, a balance, a transfer, a
	// transaction, their history; finance_setup the rest, which shapes the ledger.
	"finance": {"account_create", "accounts_list", "account_get", "account_by_id_get", "account_pair_create",
		"currencies_list", "account_names_list", "transfer_create", "transfer_get", "transfer_by_ref_get", "transfers_filter",
		"transaction_create", "transaction_get", "transaction_by_ref_get", "transactions_list", "account_transactions_list",
		"transactions_filter", "actor_system_get",
		// Tags are the folders of accounts: "open an account in folder X" is account_create with tags,
		// "put it in folder X" account_tag_add (CE-16501).
		"account_tag_add"},
	"finance_setup": {"accounts_count", "account_update", "account_status_update", "account_delete", "account_by_ref_create",
		"account_by_ref_get", "accounts_by_ref_list", "account_pair_unregister", "account_amount_set", "account_formula_get",
		"account_formula_preview", "account_formula_set", "currency_get", "currency_create", "currency_update",
		"account_name_get", "account_name_create", "account_name_update", "account_name_backend_update", "transaction_by_actor_ref_create",
		"transactions_filter_count", "transaction_children_list", "atom_transaction_create", "transfers_filter_count",
		"counter_get", "counter_by_period_get", "counter_increment", "counter_set",
		"account_tags_list", "account_tag_add", "account_tags_set", "account_actor_tags_list", "account_actor_tags_count",
		"form_accounts_list", "form_account_create",
		"transfer_form_fields_create"},
	// triggers makes a trigger, binds it to an account pair, one actor's account or a field, reads
	// what it called and re-sends a call. A trigger calls only the API users that can see it, so the
	// group shares it (access_rules_*) and reads which Corezoid processes an actor reaches
	// (actor_corezoid_processes_list); accounts_list and account_get find the pair to watch.
	"triggers": {"trigger_create", "trigger_update", "trigger_bind", "trigger_unbind",
		"trigger_calls_list", "trigger_calls_count", "trigger_call_resend",
		"account_triggers_list", "account_triggers_set", "account_actor_triggers_list", "account_actor_triggers_set",
		"actor_field_triggers_list", "actor_field_triggers_set",
		"accounts_list", "account_get", "access_rules_get", "access_rules_save", "actor_corezoid_processes_list"},
	"people": {"access_rules_get", "access_rules_save", "access_requests_list", "access_request_create", "access_request_confirm",
		"access_request_cancel", "user_get", "workspaces_list", "search_all", "actor_system_get", "chat_open", "actor_attach",
		"reaction_update", "reaction_delete", "reactions_count", "reactions_mark_read", "agents_find", "agent_get", "bbcode_tags_get",
		// User groups, and how many of a group's members signed or carried out an actor.
		"groups_list", "group_actor_stats_get",
		// Bring a person's AI Console up on a page and talk to them in it (reaction_create on its dialog).
		"ai_console_command"},
	"files": {"attachment_upload", "attachment_attach", "attachment_detach", "attachment_update", "attachments_list",
		"attachments_by_actor_list", "actor_picture_upload", "actor_picture_set_from_url"},
	"meetings": {"public_link_create", "public_link_get", "public_link_revoke", "meet_transcription_list"},
	// jobs also holds what a Smart Form brings in or takes out as an archive: its resources file
	// (check, resolve, recreate by import), its release archives, an install or upgrade from one, and
	// the Market's templates, installed the same way.
	// smart_forms keeps within its schema budget (TestSmartFormSchemaBudgets) without them.
	"jobs": {"graph_export_create", "graph_import_create", "graph_file_upload", "task_get",
		"smart_form_resources_check", "smart_form_resources_resolve", "smart_form_resources_recreate",
		"smart_form_release_archive_get", "smart_form_release_archive_retry", "smart_form_install_preview", "smart_form_install",
		"smart_form_upgrade",
		// The graph templates Market, consumer side: browse, read, preview, install, the installed
		// copies, update a Smart Form copy, rate one. Its installs are import tasks like the above.
		"market_access_get", "market_categories_list", "market_templates_list", "market_templates_count", "market_template_get",
		"market_installed_list", "market_install_preview", "market_install", "market_upgrade", "market_rate"},
	// A chart plots accounts: their nameId and currencyId come from the finance reads; chart_data_get
	// reads what a chart shows over a period.
	"charts": {"chart_create", "chart_update", "chart_data_get", "accounts_list", "account_names_list", "currencies_list",
		"saved_views_find", "saved_view_create"},
	"simulation": {"simulation_snapshot_get", "simulation_check", "simulation_run"},
	// knowledge answers questions about the graph as an ontology: what the workspace is made of,
	// one actor's card, walks and paths, where an actor is mentioned, history and whole trees
	// (the name sim-api's router uses).
	"knowledge": {"ontology_get", "entity_context_get", "graph_traverse", "graph_path_find", "actor_backlinks_get",
		"history_list", "graph_tree_get", "graph_get", "actors_search", "search_all", "layer_digest",
		// "Which payment went through contract X", "who paid whom in April": the transfer reads.
		"transfer_get", "transfers_filter", "transfer_by_ref_get"},
	// long_tasks delegates work for hours (of the kinds the stand runs: long_task_kinds) to the
	// long-running agent: a draft the person confirms in its card, then the task's status,
	// messages, sources and cancel. sim-api's router and the Hermes relay name it too. With core it is
	// the skill's whole set: layer_get checks a layer target; attachment_upload stays for a file the
	// run makes itself (the person's own files already have ids).
	"long_tasks": {"long_task_kinds", "long_task_prepare", "long_task_get", "long_task_list", "long_task_message",
		"long_task_add_source", "long_task_cancel", "layer_get", "attachment_upload"},
	"corezoid": {"corezoid_projects_list", "corezoid_stages_list", "corezoid_processes_list", "corezoid_project_get",
		"corezoid_project_create", "corezoid_project_bind", "actor_corezoid_processes_list"},
}

// consoleCoreGroups are the groups whose union is the plain console catalog of the Console's
// everyday scenarios (consoleCoreTools).
var consoleCoreGroups = []string{"core", "graph", "graph_extra", "smart_forms", "forms", "finance", "people", "files"}

// Without the relay a run gets the plain console catalog (consoleCoreTools, 62 tools), not the
// union of these groups, which is larger (their setup tools, e.g. graph edits).

// toolGroups is each tool's groups, in the order of groupOrder.
var toolGroups = func() map[string][]string {
	out := map[string][]string{}
	for _, g := range groupOrder {
		for _, name := range consoleGroups[g] {
			if !slices.Contains(out[name], g) {
				out[name] = append(out[name], g)
			}
		}
	}
	return out
}()

var groupOrder = []string{"core", "knowledge", "graph", "graph_extra", "flowchart", "smart_forms", "forms", "finance", "finance_setup", "triggers", "people", "files", "meetings", "jobs", "charts", "simulation", "corezoid", "long_tasks"}

// tagGroups writes each console tool's groups into its _meta, keeping its handler.
func tagGroups(s *server.MCPServer) {
	for name, t := range s.ListTools() {
		groups := toolGroups[name]
		if len(groups) == 0 {
			continue // TestConsoleGroups fails for a tool without a group
		}
		tool := t.Tool
		meta := &mcp.Meta{AdditionalFields: map[string]any{}}
		if tool.Meta != nil {
			meta.ProgressToken = tool.Meta.ProgressToken
			for k, v := range tool.Meta.AdditionalFields {
				meta.AdditionalFields[k] = v
			}
		}
		meta.AdditionalFields[groupsMeta] = groups
		tool.Meta = meta
		s.AddTool(tool, t.Handler)
	}
}
