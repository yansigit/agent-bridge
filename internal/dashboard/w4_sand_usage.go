package dashboard

import "agent-bridge/internal/wire"

// Schemas for the nested messages of GetSandUsageStatusResponse. Field
// numbers come from spec/proto/aiserver/v1/types.proto.

var schemaSandUpgradeRecommendation = &wire.Schema{Name: "SandUpgradeRecommendation", Fields: []wire.FieldSpec{
	{Num: 1, Name: "cta", Kind: wire.KMessage, Msg: schemaErrorButton},
	{Num: 2, Name: "disabled", Kind: wire.KBool},
	{Num: 3, Name: "supporting_text", Kind: wire.KString, Optional: true},
	{Num: 4, Name: "kind", Kind: wire.KString, Optional: true},
}}

var schemaErrorButton = &wire.Schema{Name: "ErrorButton", Fields: []wire.FieldSpec{
	{Num: 1, Name: "label", Kind: wire.KString},
	{Num: 2, Name: "upgrade", Kind: wire.KMessage, Msg: schemaUpgradeAction},
	{Num: 3, Name: "switch_model", Kind: wire.KMessage, Msg: schemaSwitchModelAction},
	{Num: 4, Name: "configure_spend_limit", Kind: wire.KMessage, Msg: schemaConfigureSpendLimitAction},
	{Num: 5, Name: "url", Kind: wire.KMessage, Msg: schemaUrlAction},
	{Num: 6, Name: "upgrade_choice", Kind: wire.KMessage, Msg: schemaUpgradeChoice},
	{Num: 7, Name: "dashboard_action", Kind: wire.KMessage, Msg: schemaDashboardAction},
	{Num: 8, Name: "reload_window", Kind: wire.KMessage, Msg: schemaReloadWindowAction},
	{Num: 9, Name: "client_action", Kind: wire.KMessage, Msg: schemaClientAction},
}}

var schemaUpgradeAction = &wire.Schema{Name: "UpgradeAction", Fields: []wire.FieldSpec{
	{Num: 1, Name: "membership_to_upgrade_to", Kind: wire.KString},
	{Num: 2, Name: "try_immediate_upgrade", Kind: wire.KBool, Optional: true},
	{Num: 3, Name: "allow_trial", Kind: wire.KBool, Optional: true},
	{Num: 4, Name: "dashboard_action", Kind: wire.KMessage, Optional: true, Msg: schemaDashboardAction},
}}

var schemaDashboardAction = &wire.Schema{Name: "DashboardAction", Fields: []wire.FieldSpec{
	{Num: 1, Name: "action", Kind: wire.KString},
	{Num: 2, Name: "args", Kind: wire.KMapStringString},
	{Num: 3, Name: "success_message", Kind: wire.KString, Optional: true},
}}

var schemaSwitchModelAction = &wire.Schema{Name: "SwitchModelAction", Fields: []wire.FieldSpec{
	{Num: 1, Name: "suggested_model", Kind: wire.KString, Optional: true},
	{Num: 2, Name: "parameters", Kind: wire.KMessage, Repeated: true, Msg: schemaSwitchModelAction_ModelParameterValue},
	{Num: 3, Name: "max_mode", Kind: wire.KBool, Optional: true},
}}

var schemaSwitchModelAction_ModelParameterValue = &wire.Schema{Name: "SwitchModelAction.ModelParameterValue", Fields: []wire.FieldSpec{
	{Num: 1, Name: "id", Kind: wire.KString},
	{Num: 2, Name: "value", Kind: wire.KString},
}}

var schemaConfigureSpendLimitAction = &wire.Schema{Name: "ConfigureSpendLimitAction", Fields: []wire.FieldSpec{
	{Num: 1, Name: "confirm_label", Kind: wire.KString},
}}

var schemaUrlAction = &wire.Schema{Name: "UrlAction", Fields: []wire.FieldSpec{
	{Num: 1, Name: "url", Kind: wire.KString},
}}

var schemaUpgradeChoice = &wire.Schema{Name: "UpgradeChoice", Fields: []wire.FieldSpec{}}

var schemaReloadWindowAction = &wire.Schema{Name: "ReloadWindowAction", Fields: []wire.FieldSpec{}}

var schemaClientAction = &wire.Schema{Name: "ClientAction", Fields: []wire.FieldSpec{
	{Num: 1, Name: "command_id", Kind: wire.KString},
	{Num: 2, Name: "args", Kind: wire.KMapStringString},
}}

var schemaSandOnDemandSettings = &wire.Schema{Name: "SandOnDemandSettings", Fields: []wire.FieldSpec{
	{Num: 1, Name: "visible", Kind: wire.KBool},
	{Num: 2, Name: "eligible", Kind: wire.KBool},
	{Num: 3, Name: "enabled", Kind: wire.KBool},
	{Num: 4, Name: "dashboard_url", Kind: wire.KString},
}}
