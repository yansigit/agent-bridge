# Bridge parity report

This report is generated from the RPC lists in `spec/proto/aiserver/v1/GrokBotService.proto` and `spec/proto/aiserver/v1/DashboardService.proto`. Run `python3 tools/parity_report.py` from the repository root to regenerate it, or `python3 tools/parity_report.py --check` to verify that the checked-in copy is current. An RPC is marked implemented when its name appears as a quoted Go string literal in a non-test `.go` file under the corresponding `internal/grokbot` or `internal/dashboard` package.

## Summary

| Service | Implemented | Excluded: approval-resolution | Excluded: host-internal | Excluded: team-admin | Excluded: admin | Excluded total | Deferred | Total |
|---|---|---|---|---|---|---|---|---|
| GrokBotService | 95 | 7 | 26 | 10 | 17 | 60 | 22 | 177 |
| DashboardService | 16 | 0 | 0 | 0 | 0 | 0 | 29 | 45 |
| **Overall** | 111 | 7 | 26 | 10 | 17 | 60 | 51 | 222 |

## Excluded RPCs

### approval-resolution

Human approval control: stays in the app. A bridge/agent must not be able to resolve its own approvals.

- SetOnePasswordAlwaysAllow
- ApproveOnePasswordCredentialRequest
- DenyOnePasswordCredentialRequest
- ResolveGrokBotCredentialRequest
- ResolveGrokBotAutoReviewApproval
- ResolveGrokBotLocalToolPermission
- ResolveGrokBotVirtualCardApproval

### host-internal

Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods).

- AdminUpdateSandBoxHost
- AdminGetSandBoxHostStatus
- NotifySandAgentTurnFinished
- ReportSandBoxHostState
- CreateGrokBotMarketplaceListingInternal
- ListGrokBotMarketplaceListingsInternal
- GetGrokBotMarketplaceListingInternal
- UpdateGrokBotMarketplaceListingInternal
- SetGrokBotMarketplaceListingStatusInternal
- PresignGrokBotMarketplaceImageUploadInternal
- CreateGrokBotMarketplaceCreatorInternal
- ListGrokBotMarketplaceCreatorsInternal
- GetGrokBotMarketplaceCreatorInternal
- UpdateGrokBotMarketplaceCreatorInternal
- PresignGrokBotMarketplaceCreatorProfileUploadInternal
- PreviewGrokBotMarketplaceSourceInternal
- CreateGrokBotMarketplaceCategoryInternal
- ListGrokBotMarketplaceCategoriesInternal
- GetGrokBotMarketplaceCategoryInternal
- UpdateGrokBotMarketplaceCategoryInternal
- GetGrokBotMarketplaceListingTemplateInternal
- GetGrokBotMarketplaceListingSourceTemplateInternal
- DeleteGrokBotMarketplaceListingInternal
- UpdateGrokBotMarketplaceListingTemplateInternal
- GetGrokBotHarnessMigrationStatusInternal
- ClearGrokBotHarnessMigrationHoldInternal

### team-admin

Requires team-admin host identity (bulk team sandbox operations and other team admin operations).

- SaveTeamSandSetupManifest
- DeleteTeamSandSetupManifest
- ListTeamMemberSandBoxes
- KillTeamMemberSandBox
- RecreateTeamMemberSandBox
- GetTeamMemberSandBoxMigrationStatus
- StartBulkTeamMemberSandBoxOperation
- GetBulkTeamMemberSandBoxOperationStatus
- AdminListGrokBotTeamAgents
- AdminGetGrokBotTeamAgentSharedState

### admin

Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively.

- AdminRecreateSandBox
- AdminForceRecreateSandBox
- AdminGetSandBoxStoreStatus
- AdminSnapshotSandBoxStore
- AdminListSandBoxStoreManifestVersions
- AdminRestoreSandBoxStoreSnapshot
- AdminHibernateSandBox
- AdminListSandAgents
- AdminGetSandAgentTranscriptPage
- AdminWatchSandBoxMigration
- AdminListGrokBotSessionBoxes
- AdminGetGrokBotSessionBox
- AdminReapGrokBotSessionBoxNow
- AdminHibernateGrokBotSessionBox
- AdminForceDeleteGrokBotSessionBox
- AdminDeleteGrokBotAgent
- AdminRetryGrokBotSlackAppRemoval

## GrokBotService

| # | RPC | Request -> Response | Status | Category/Reason or Go files |
|---|---|---|---|---|
| 1 | EnsureSandBox | EnsureSandBoxRequest -> EnsureSandBoxResponse | implemented | internal/grokbot/client.go |
| 2 | EnsureSandBoxWindow | EnsureSandBoxWindowRequest -> EnsureSandBoxResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 3 | RecreateSandBox | RecreateSandBoxRequest -> RecreateSandBoxResponse | implemented | internal/grokbot/w3_sandbox.go |
| 4 | ForceRecreateSandBox | ForceRecreateSandBoxRequest -> RecreateSandBoxResponse | implemented | internal/grokbot/w3_sandbox.go |
| 5 | AdminRecreateSandBox | AdminRecreateSandBoxRequest -> RecreateSandBoxResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 6 | AdminForceRecreateSandBox | AdminForceRecreateSandBoxRequest -> RecreateSandBoxResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 7 | PresignSandBoxStoreWrites | PresignSandBoxStoreWritesRequest -> PresignSandBoxStoreWritesResponse | implemented | internal/grokbot/v5.go |
| 8 | CompleteSandBoxStoreMultipartWrites | CompleteSandBoxStoreMultipartWritesRequest -> CompleteSandBoxStoreMultipartWritesResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 9 | AbortSandBoxStoreMultipartWrites | AbortSandBoxStoreMultipartWritesRequest -> AbortSandBoxStoreMultipartWritesResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 10 | PresignSandBoxStoreReads | PresignSandBoxStoreReadsRequest -> PresignSandBoxStoreReadsResponse | implemented | internal/grokbot/client.go, internal/grokbot/w2_store.go |
| 11 | StatSandBoxStoreObject | StatSandBoxStoreObjectRequest -> StatSandBoxStoreObjectResponse | implemented | internal/grokbot/w2_store.go |
| 12 | ListSandBoxStoreObjects | ListSandBoxStoreObjectsRequest -> ListSandBoxStoreObjectsResponse | implemented | internal/grokbot/v5.go |
| 13 | AdminGetSandBoxStoreStatus | AdminSandBoxStoreStatusRequest -> AdminSandBoxStoreStatusResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 14 | AdminUpdateSandBoxHost | AdminUpdateSandBoxHostRequest -> AdminUpdateSandBoxHostResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 15 | AdminGetSandBoxHostStatus | AdminSandBoxHostStatusRequest -> AdminSandBoxHostStatusResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 16 | AdminSnapshotSandBoxStore | AdminSnapshotSandBoxStoreRequest -> AdminSnapshotSandBoxStoreResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 17 | AdminListSandBoxStoreManifestVersions | AdminListSandBoxStoreManifestVersionsRequest -> AdminListSandBoxStoreManifestVersionsResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 18 | AdminRestoreSandBoxStoreSnapshot | AdminRestoreSandBoxStoreSnapshotRequest -> AdminRestoreSandBoxStoreSnapshotResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 19 | AdminHibernateSandBox | AdminHibernateSandBoxRequest -> AdminHibernateSandBoxResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 20 | AdminListSandAgents | AdminListSandAgentsRequest -> AdminListSandAgentsResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 21 | AdminGetSandAgentTranscriptPage | AdminGetSandAgentTranscriptPageRequest -> AdminGetSandAgentTranscriptPageResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 22 | WatchSandBoxMigration | WatchSandBoxMigrationRequest -> stream SandBoxMigrationEvent | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 23 | AdminWatchSandBoxMigration | AdminWatchSandBoxMigrationRequest -> stream SandBoxMigrationEvent | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 24 | GetSandBoxRunState | GetSandBoxRunStateRequest -> GetSandBoxRunStateResponse | implemented | internal/grokbot/client.go |
| 25 | GetSandBoxUpgradeSchedule | GetSandBoxUpgradeScheduleRequest -> GetSandBoxUpgradeScheduleResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 26 | ScheduleSandBoxUpgrade | ScheduleSandBoxUpgradeRequest -> ScheduleSandBoxUpgradeResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 27 | CancelSandBoxUpgrade | CancelSandBoxUpgradeRequest -> CancelSandBoxUpgradeResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 28 | RescheduleSandBoxUpgrade | RescheduleSandBoxUpgradeRequest -> RescheduleSandBoxUpgradeResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 29 | ListSandBoxes | ListSandBoxesRequest -> ListSandBoxesResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 30 | NotifySandAgentTurnFinished | NotifySandAgentTurnFinishedRequest -> NotifySandAgentTurnFinishedResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 31 | ListSandSetupManifests | ListSandSetupManifestsRequest -> ListSandSetupManifestsResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 32 | ListTeamSandSetupManifests | ListTeamSandSetupManifestsRequest -> ListTeamSandSetupManifestsResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 33 | SaveTeamSandSetupManifest | SaveTeamSandSetupManifestRequest -> SaveTeamSandSetupManifestResponse | excluded | **team-admin** - Requires team-admin host identity (bulk team sandbox operations and other team admin operations). |
| 34 | DeleteTeamSandSetupManifest | DeleteTeamSandSetupManifestRequest -> DeleteTeamSandSetupManifestResponse | excluded | **team-admin** - Requires team-admin host identity (bulk team sandbox operations and other team admin operations). |
| 35 | ListTeamMemberSandBoxes | ListTeamMemberSandBoxesRequest -> ListTeamMemberSandBoxesResponse | excluded | **team-admin** - Requires team-admin host identity (bulk team sandbox operations and other team admin operations). |
| 36 | KillTeamMemberSandBox | KillTeamMemberSandBoxRequest -> KillTeamMemberSandBoxResponse | excluded | **team-admin** - Requires team-admin host identity (bulk team sandbox operations and other team admin operations). |
| 37 | RecreateTeamMemberSandBox | RecreateTeamMemberSandBoxRequest -> RecreateSandBoxResponse | excluded | **team-admin** - Requires team-admin host identity (bulk team sandbox operations and other team admin operations). |
| 38 | GetTeamMemberSandBoxMigrationStatus | GetTeamMemberSandBoxMigrationStatusRequest -> GetTeamMemberSandBoxMigrationStatusResponse | excluded | **team-admin** - Requires team-admin host identity (bulk team sandbox operations and other team admin operations). |
| 39 | StartBulkTeamMemberSandBoxOperation | StartBulkTeamMemberSandBoxOperationRequest -> StartBulkTeamMemberSandBoxOperationResponse | excluded | **team-admin** - Requires team-admin host identity (bulk team sandbox operations and other team admin operations). |
| 40 | GetBulkTeamMemberSandBoxOperationStatus | GetBulkTeamMemberSandBoxOperationStatusRequest -> GetBulkTeamMemberSandBoxOperationStatusResponse | excluded | **team-admin** - Requires team-admin host identity (bulk team sandbox operations and other team admin operations). |
| 41 | MintSandVoiceCallSecret | MintSandVoiceCallSecretRequest -> MintSandVoiceCallSecretResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 42 | BeginOnePasswordConnection | BeginOnePasswordConnectionRequest -> BeginOnePasswordConnectionResponse | implemented | internal/grokbot/w3_onepassword.go |
| 43 | CompleteOnePasswordConnection | CompleteOnePasswordConnectionRequest -> OnePasswordState | implemented | internal/grokbot/w3_onepassword.go |
| 44 | GetOnePasswordState | GetOnePasswordStateRequest -> OnePasswordState | implemented | internal/grokbot/w3_onepassword.go |
| 45 | SyncOnePasswordConnections | SyncOnePasswordConnectionsRequest -> OnePasswordState | implemented | internal/grokbot/w3_onepassword.go |
| 46 | DeleteOnePasswordConnection | DeleteOnePasswordConnectionRequest -> OnePasswordState | implemented | internal/grokbot/w3_onepassword.go |
| 47 | SetOnePasswordAlwaysAllow | SetOnePasswordAlwaysAllowRequest -> OnePasswordState | excluded | **approval-resolution** - Human approval control: stays in the app. A bridge/agent must not be able to resolve its own approvals. |
| 48 | ApproveOnePasswordCredentialRequest | ApproveOnePasswordCredentialRequestRequest -> OnePasswordCredentialDecisionResponse | excluded | **approval-resolution** - Human approval control: stays in the app. A bridge/agent must not be able to resolve its own approvals. |
| 49 | DenyOnePasswordCredentialRequest | DenyOnePasswordCredentialRequestRequest -> OnePasswordCredentialDecisionResponse | excluded | **approval-resolution** - Human approval control: stays in the app. A bridge/agent must not be able to resolve its own approvals. |
| 50 | CommitGrokBotTranscriptEntries | CommitGrokBotTranscriptEntriesRequest -> CommitGrokBotTranscriptEntriesResponse | implemented | internal/grokbot/w2_transcript.go |
| 51 | ListGrokBotTranscriptEntries | ListGrokBotTranscriptEntriesRequest -> ListGrokBotTranscriptEntriesResponse | implemented | internal/grokbot/client.go |
| 52 | WatchGrokBotTranscripts | WatchGrokBotTranscriptsRequest -> stream GrokBotTranscriptWatchFrame | implemented | internal/grokbot/v4.go |
| 53 | SetGrokBotAgentClientState | SetGrokBotAgentClientStateRequest -> SetGrokBotAgentClientStateResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 54 | ListGrokBotAgentSessions | ListGrokBotAgentSessionsRequest -> ListGrokBotAgentSessionsResponse | implemented | internal/grokbot/client.go |
| 55 | ReadGrokBotAgentAttachmentChunk | ReadGrokBotAgentAttachmentChunkRequest -> ReadGrokBotAgentAttachmentChunkResponse | implemented | internal/grokbot/w2_attachment.go |
| 56 | UploadGrokBotAgentAttachmentChunk | UploadGrokBotAgentAttachmentChunkRequest -> UploadGrokBotAgentAttachmentChunkResponse | implemented | internal/grokbot/w2_attachment.go |
| 57 | ReportGrokBotClientPresence | ReportGrokBotClientPresenceRequest -> ReportGrokBotClientPresenceResponse | implemented | internal/grokbot/w3_feedback.go |
| 58 | ReportSandBoxHostState | ReportSandBoxHostStateRequest -> ReportSandBoxHostStateResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 59 | ListGrokBotAgentAutomations | ListGrokBotAgentAutomationsRequest -> ListGrokBotAgentAutomationsResponse | implemented | internal/grokbot/v5.go |
| 60 | ListGrokBotAccountAutomations | ListGrokBotAccountAutomationsRequest -> ListGrokBotAccountAutomationsResponse | implemented | internal/grokbot/v5.go |
| 61 | ListGrokBotAgentTodos | ListGrokBotAgentTodosRequest -> ListGrokBotAgentTodosResponse | implemented | internal/grokbot/v5.go |
| 62 | SetGrokBotAgentAutomationEnabled | SetGrokBotAgentAutomationEnabledRequest -> SetGrokBotAgentAutomationEnabledResponse | implemented | internal/grokbot/w2_memory_automation.go |
| 63 | DeleteGrokBotAgentAutomation | DeleteGrokBotAgentAutomationRequest -> DeleteGrokBotAgentAutomationResponse | implemented | internal/grokbot/w2_memory_automation.go |
| 64 | ListGrokBotAgentSkills | ListGrokBotAgentSkillsRequest -> ListGrokBotAgentSkillsResponse | implemented | internal/grokbot/v5.go |
| 65 | GetGrokBotUserMcpSettings | GetGrokBotUserMcpSettingsRequest -> GetGrokBotUserMcpSettingsResponse | implemented | internal/grokbot/w3_settings.go |
| 66 | SetGrokBotUserMcpSettings | SetGrokBotUserMcpSettingsRequest -> SetGrokBotUserMcpSettingsResponse | implemented | internal/grokbot/w3_settings.go |
| 67 | GetGrokBotUserRuntimeSettings | GetGrokBotUserRuntimeSettingsRequest -> GetGrokBotUserRuntimeSettingsResponse | implemented | internal/grokbot/v5.go |
| 68 | UpdateGrokBotUserRuntimeSettings | UpdateGrokBotUserRuntimeSettingsRequest -> UpdateGrokBotUserRuntimeSettingsResponse | implemented | internal/grokbot/w3_settings.go |
| 69 | CreateGrokBotAgent | CreateGrokBotAgentRequest -> CreateGrokBotAgentResponse | implemented | internal/grokbot/agent_create.go |
| 70 | CreateGrokBotTemporalAgent | CreateGrokBotAgentRequest -> CreateGrokBotAgentResponse | implemented | internal/grokbot/agent_create.go |
| 71 | ListGrokBotAgents | ListGrokBotAgentsRequest -> ListGrokBotAgentsResponse | implemented | internal/grokbot/client.go |
| 72 | GetGrokBotRuntimeCapabilities | GetGrokBotRuntimeCapabilitiesRequest -> GetGrokBotRuntimeCapabilitiesResponse | implemented | internal/grokbot/v5.go |
| 73 | EnsureGrokBotBoxHarnessMigrationPass | EnsureGrokBotBoxHarnessMigrationPassRequest -> EnsureGrokBotBoxHarnessMigrationPassResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 74 | SetGrokBotAgentVisibility | SetGrokBotAgentVisibilityRequest -> SetGrokBotAgentVisibilityResponse | implemented | internal/grokbot/w3_settings.go |
| 75 | UpdateGrokBotAgent | UpdateGrokBotAgentRequest -> UpdateGrokBotAgentResponse | implemented | internal/grokbot/agent_manage.go |
| 76 | DeleteGrokBotAgent | DeleteGrokBotAgentRequest -> DeleteGrokBotAgentResponse | implemented | internal/grokbot/agent_manage.go |
| 77 | ListGrokBotSecrets | ListGrokBotSecretsRequest -> ListGrokBotSecretsResponse | implemented | internal/grokbot/v5.go |
| 78 | PutGrokBotSecret | PutGrokBotSecretRequest -> PutGrokBotSecretResponse | implemented | internal/grokbot/w2_secrets.go |
| 79 | DeleteGrokBotSecret | DeleteGrokBotSecretRequest -> DeleteGrokBotSecretResponse | implemented | internal/grokbot/w2_secrets.go |
| 80 | GetGrokBotAgentPlugins | GetGrokBotAgentPluginsRequest -> GetGrokBotAgentPluginsResponse | implemented | internal/grokbot/v5.go |
| 81 | SetGrokBotAgentPlugins | SetGrokBotAgentPluginsRequest -> SetGrokBotAgentPluginsResponse | implemented | internal/grokbot/w3_settings.go |
| 82 | SetGrokBotAgentPluginVariables | SetGrokBotAgentPluginVariablesRequest -> SetGrokBotAgentPluginVariablesResponse | implemented | internal/grokbot/w3_settings.go |
| 83 | UpdateGrokBotAgentMarketplace | UpdateGrokBotAgentMarketplaceRequest -> UpdateGrokBotAgentMarketplaceResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 84 | AddGrokBotAgentSkill | AddGrokBotAgentSkillRequest -> AddGrokBotAgentSkillResponse | implemented | internal/grokbot/v5.go |
| 85 | UpdateGrokBotAgentSkill | UpdateGrokBotAgentSkillRequest -> UpdateGrokBotAgentSkillResponse | implemented | internal/grokbot/w2_skills.go |
| 86 | RemoveGrokBotAgentSkill | RemoveGrokBotAgentSkillRequest -> RemoveGrokBotAgentSkillResponse | implemented | internal/grokbot/v5.go |
| 87 | GetGrokBotAgentPluginFile | GetGrokBotAgentPluginFileRequest -> GetGrokBotAgentPluginFileResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 88 | CreateGrokBotTemplate | CreateGrokBotTemplateRequest -> CreateGrokBotTemplateResponse | implemented | internal/grokbot/w3_templates.go |
| 89 | ListGrokBotTemplates | ListGrokBotTemplatesRequest -> ListGrokBotTemplatesResponse | implemented | internal/grokbot/v5.go |
| 90 | DeleteGrokBotTemplate | DeleteGrokBotTemplateRequest -> DeleteGrokBotTemplateResponse | implemented | internal/grokbot/w3_templates.go |
| 91 | SetGrokBotTemplateVisibility | SetGrokBotTemplateVisibilityRequest -> SetGrokBotTemplateVisibilityResponse | implemented | internal/grokbot/w3_templates.go |
| 92 | ActivateGrokBotTemplateVersion | ActivateGrokBotTemplateVersionRequest -> ActivateGrokBotTemplateVersionResponse | implemented | internal/grokbot/w3_templates.go |
| 93 | GetGrokBotTemplateVersion | GetGrokBotTemplateVersionRequest -> GetGrokBotTemplateVersionResponse | implemented | internal/grokbot/w3_templates.go |
| 94 | GetGrokBotTemplateForSourceAgent | GetGrokBotTemplateForSourceAgentRequest -> GetGrokBotTemplateForSourceAgentResponse | implemented | internal/grokbot/w3_templates.go |
| 95 | GetGrokBotTemplateExportPolicy | GetGrokBotTemplateExportPolicyRequest -> GetGrokBotTemplateExportPolicyResponse | implemented | internal/grokbot/w3_templates.go |
| 96 | GetPublicGrokBotTemplate | GetPublicGrokBotTemplateRequest -> GetPublicGrokBotTemplateResponse | implemented | internal/grokbot/w3_templates.go |
| 97 | ListPublicGrokBotMarketplaceListings | ListPublicGrokBotMarketplaceListingsRequest -> ListPublicGrokBotMarketplaceListingsResponse | implemented | internal/grokbot/w3_marketplace.go |
| 98 | GetPublicGrokBotMarketplaceListing | GetPublicGrokBotMarketplaceListingRequest -> GetPublicGrokBotMarketplaceListingResponse | implemented | internal/grokbot/w3_marketplace.go |
| 99 | GetGrokBotTemplateImportDetails | GetGrokBotTemplateImportDetailsRequest -> GetGrokBotTemplateImportDetailsResponse | implemented | internal/grokbot/w3_templates.go |
| 100 | CreateGrokBotAgentFromTemplate | CreateGrokBotAgentFromTemplateRequest -> CreateGrokBotAgentFromTemplateResponse | implemented | internal/grokbot/w3_templates.go |
| 101 | SendGrokBotUserMessage | SendGrokBotUserMessageRequest -> SendGrokBotUserMessageResponse | implemented | internal/grokbot/client.go |
| 102 | GetGrokBotSendStatus | GetGrokBotSendStatusRequest -> GetGrokBotSendStatusResponse | implemented | internal/grokbot/client.go |
| 103 | InterruptGrokBotAgentRun | InterruptGrokBotAgentRunRequest -> InterruptGrokBotAgentRunResponse | implemented | internal/grokbot/w2_chat.go |
| 104 | RespondGrokBotWidget | RespondGrokBotWidgetRequest -> RespondGrokBotWidgetResponse | implemented | internal/grokbot/w2_widget.go |
| 105 | SubmitGrokBotSecret | SubmitGrokBotSecretRequest -> SubmitGrokBotSecretResponse | implemented | internal/grokbot/w2_widget.go |
| 106 | ResolveGrokBotCredentialRequest | ResolveGrokBotCredentialRequestRequest -> ResolveGrokBotCredentialRequestResponse | excluded | **approval-resolution** - Human approval control: stays in the app. A bridge/agent must not be able to resolve its own approvals. |
| 107 | DismissGrokBotWidget | DismissGrokBotWidgetRequest -> DismissGrokBotWidgetResponse | implemented | internal/grokbot/w2_widget.go |
| 108 | SubmitGrokBotUserForm | SubmitGrokBotUserFormRequest -> SubmitGrokBotUserFormResponse | implemented | internal/grokbot/w3_formvault.go |
| 109 | DismissGrokBotUserForm | DismissGrokBotUserFormRequest -> DismissGrokBotUserFormResponse | implemented | internal/grokbot/w3_formvault.go |
| 110 | SendGrokBotDraft | SendGrokBotDraftRequest -> SendGrokBotDraftResponse | implemented | internal/grokbot/w2_chat.go |
| 111 | DiscardGrokBotDraft | DiscardGrokBotDraftRequest -> DiscardGrokBotDraftResponse | implemented | internal/grokbot/w2_chat.go |
| 112 | ReactToGrokBotMessage | ReactToGrokBotMessageRequest -> ReactToGrokBotMessageResponse | implemented | internal/grokbot/w2_chat.go |
| 113 | VoteGrokBotFeedback | VoteGrokBotFeedbackRequest -> VoteGrokBotFeedbackResponse | implemented | internal/grokbot/w3_feedback.go |
| 114 | SendGrokBotAgentMessage | SendGrokBotAgentMessageRequest -> SendGrokBotAgentMessageResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 115 | ResolveGrokBotAutoReviewApproval | ResolveGrokBotAutoReviewApprovalRequest -> ResolveGrokBotAutoReviewApprovalResponse | excluded | **approval-resolution** - Human approval control: stays in the app. A bridge/agent must not be able to resolve its own approvals. |
| 116 | ResolveGrokBotLocalToolPermission | ResolveGrokBotLocalToolPermissionRequest -> ResolveGrokBotLocalToolPermissionResponse | excluded | **approval-resolution** - Human approval control: stays in the app. A bridge/agent must not be able to resolve its own approvals. |
| 117 | RaiseGrokBotVirtualCard | RaiseGrokBotVirtualCardRequest -> RaiseGrokBotVirtualCardResponse | implemented | internal/grokbot/w3_card.go |
| 118 | ResolveGrokBotVirtualCardApproval | ResolveGrokBotVirtualCardApprovalRequest -> ResolveGrokBotVirtualCardApprovalResponse | excluded | **approval-resolution** - Human approval control: stays in the app. A bridge/agent must not be able to resolve its own approvals. |
| 119 | ListGrokBotStripeLinkPaymentMethods | ListGrokBotStripeLinkPaymentMethodsRequest -> ListGrokBotStripeLinkPaymentMethodsResponse | implemented | internal/grokbot/w3_card.go |
| 120 | IssueGrokBotUserComputerCredential | IssueGrokBotUserComputerCredentialRequest -> IssueGrokBotUserComputerCredentialResponse | implemented | internal/grokbot/w2_computer.go |
| 121 | WatchGrokBotUserComputerRequests | WatchGrokBotUserComputerRequestsRequest -> stream WatchGrokBotUserComputerRequestsEvent | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 122 | PollGrokBotUserComputerRequests | PollGrokBotUserComputerRequestsRequest -> PollGrokBotUserComputerRequestsResponse | implemented | internal/grokbot/w2_computer.go |
| 123 | SubmitGrokBotUserComputerResponses | SubmitGrokBotUserComputerResponsesRequest -> SubmitGrokBotUserComputerResponsesResponse | implemented | internal/grokbot/w2_computer.go |
| 124 | ListGrokBotUserComputers | ListGrokBotUserComputersRequest -> ListGrokBotUserComputersResponse | implemented | internal/grokbot/client.go |
| 125 | OpenGrokBotUserComputerRequest | OpenGrokBotUserComputerRequestRequest -> stream GrokBotUserComputerResponseFrame | implemented | internal/grokbot/w2_computer.go |
| 126 | CancelGrokBotUserComputerRequest | CancelGrokBotUserComputerRequestRequest -> CancelGrokBotUserComputerRequestResponse | implemented | internal/grokbot/w2_computer.go |
| 127 | EndGrokBotBoxHandoff | EndGrokBotBoxHandoffRequest -> EndGrokBotBoxHandoffResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 128 | RequestGrokBotRoomMemberTurn | RequestGrokBotRoomMemberTurnRequest -> RequestGrokBotRoomMemberTurnResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 129 | CancelGrokBotRoomMemberTurn | CancelGrokBotRoomMemberTurnRequest -> CancelGrokBotRoomMemberTurnResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 130 | DeliverGrokBotRoomMemberTurnResult | DeliverGrokBotRoomMemberTurnResultRequest -> DeliverGrokBotRoomMemberTurnResultResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 131 | CreateGrokBotRoom | CreateGrokBotRoomRequest -> CreateGrokBotRoomResponse | implemented | internal/grokbot/v4.go |
| 132 | SetGrokBotRoomMembers | SetGrokBotRoomMembersRequest -> SetGrokBotRoomMembersResponse | implemented | internal/grokbot/v4.go |
| 133 | GetGrokBotSlackInstallState | GetGrokBotSlackInstallStateRequest -> GetGrokBotSlackInstallStateResponse | implemented | internal/grokbot/w3_slack.go |
| 134 | StartGrokBotSlackConnect | StartGrokBotSlackConnectRequest -> StartGrokBotSlackConnectResponse | implemented | internal/grokbot/w3_slack.go |
| 135 | InstallGrokBotSlackApp | InstallGrokBotSlackAppRequest -> InstallGrokBotSlackAppResponse | implemented | internal/grokbot/w3_slack.go |
| 136 | ReinstallGrokBotSlackApp | ReinstallGrokBotSlackAppRequest -> ReinstallGrokBotSlackAppResponse | implemented | internal/grokbot/w3_slack.go |
| 137 | UninstallGrokBotSlackApp | UninstallGrokBotSlackAppRequest -> UninstallGrokBotSlackAppResponse | implemented | internal/grokbot/w3_slack.go |
| 138 | CreateGrokBotMarketplaceListingInternal | CreateGrokBotMarketplaceListingInternalRequest -> GrokBotMarketplaceListing | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 139 | ListGrokBotMarketplaceListingsInternal | ListGrokBotMarketplaceListingsInternalRequest -> ListGrokBotMarketplaceListingsInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 140 | GetGrokBotMarketplaceListingInternal | GetGrokBotMarketplaceListingInternalRequest -> GrokBotMarketplaceListing | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 141 | UpdateGrokBotMarketplaceListingInternal | UpdateGrokBotMarketplaceListingInternalRequest -> GrokBotMarketplaceListing | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 142 | SetGrokBotMarketplaceListingStatusInternal | SetGrokBotMarketplaceListingStatusInternalRequest -> GrokBotMarketplaceListing | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 143 | PresignGrokBotMarketplaceImageUploadInternal | PresignGrokBotMarketplaceImageUploadInternalRequest -> PresignGrokBotMarketplaceImageUploadInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 144 | CreateGrokBotMarketplaceCreatorInternal | CreateGrokBotMarketplaceCreatorInternalRequest -> GrokBotMarketplaceCreator | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 145 | ListGrokBotMarketplaceCreatorsInternal | ListGrokBotMarketplaceCreatorsInternalRequest -> ListGrokBotMarketplaceCreatorsInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 146 | GetGrokBotMarketplaceCreatorInternal | GetGrokBotMarketplaceCreatorInternalRequest -> GrokBotMarketplaceCreator | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 147 | UpdateGrokBotMarketplaceCreatorInternal | UpdateGrokBotMarketplaceCreatorInternalRequest -> GrokBotMarketplaceCreator | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 148 | PresignGrokBotMarketplaceCreatorProfileUploadInternal | PresignGrokBotMarketplaceCreatorProfileUploadInternalRequest -> PresignGrokBotMarketplaceImageUploadInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 149 | PreviewGrokBotMarketplaceSourceInternal | PreviewGrokBotMarketplaceSourceInternalRequest -> PreviewGrokBotMarketplaceSourceInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 150 | CreateGrokBotMarketplaceCategoryInternal | CreateGrokBotMarketplaceCategoryInternalRequest -> GrokBotMarketplaceCategory | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 151 | ListGrokBotMarketplaceCategoriesInternal | ListGrokBotMarketplaceCategoriesInternalRequest -> ListGrokBotMarketplaceCategoriesInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 152 | GetGrokBotMarketplaceCategoryInternal | GetGrokBotMarketplaceCategoryInternalRequest -> GrokBotMarketplaceCategory | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 153 | UpdateGrokBotMarketplaceCategoryInternal | UpdateGrokBotMarketplaceCategoryInternalRequest -> GrokBotMarketplaceCategory | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 154 | GetGrokBotMarketplaceListingTemplateInternal | GetGrokBotMarketplaceListingTemplateInternalRequest -> GetGrokBotMarketplaceListingTemplateInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 155 | GetGrokBotMarketplaceListingSourceTemplateInternal | GetGrokBotMarketplaceListingSourceTemplateInternalRequest -> GetGrokBotMarketplaceListingSourceTemplateInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 156 | DeleteGrokBotMarketplaceListingInternal | DeleteGrokBotMarketplaceListingInternalRequest -> DeleteGrokBotMarketplaceListingInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 157 | UpdateGrokBotMarketplaceListingTemplateInternal | UpdateGrokBotMarketplaceListingTemplateInternalRequest -> GetGrokBotMarketplaceListingTemplateInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 158 | GetGrokBotHarnessMigrationStatusInternal | GetGrokBotHarnessMigrationStatusInternalRequest -> GetGrokBotHarnessMigrationStatusInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 159 | ClearGrokBotHarnessMigrationHoldInternal | ClearGrokBotHarnessMigrationHoldInternalRequest -> ClearGrokBotHarnessMigrationHoldInternalResponse | excluded | **host-internal** - Host/internal plumbing, not a user-facing operation (sandbox host reporting/status, turn-finished notification, harness migration internals, marketplace internal admin methods). |
| 160 | ListGrokBotUserFormVaultEntries | ListGrokBotUserFormVaultEntriesRequest -> ListGrokBotUserFormVaultEntriesResponse | implemented | internal/grokbot/w3_formvault.go |
| 161 | UpsertGrokBotUserFormVaultEntry | UpsertGrokBotUserFormVaultEntryRequest -> UpsertGrokBotUserFormVaultEntryResponse | implemented | internal/grokbot/w3_formvault.go |
| 162 | DeleteGrokBotUserFormVaultEntry | DeleteGrokBotUserFormVaultEntryRequest -> DeleteGrokBotUserFormVaultEntryResponse | implemented | internal/grokbot/w3_formvault.go |
| 163 | ListGrokBotUserFormVaultKeys | ListGrokBotUserFormVaultKeysRequest -> ListGrokBotUserFormVaultKeysResponse | implemented | internal/grokbot/w3_formvault.go |
| 164 | PublishGrokBotUserSkillsSnapshot | PublishGrokBotUserSkillsSnapshotRequest -> PublishGrokBotUserSkillsSnapshotResponse | implemented | internal/grokbot/w2_skills.go |
| 165 | InvalidateGrokBotUserSkillsCache | InvalidateGrokBotUserSkillsCacheRequest -> InvalidateGrokBotUserSkillsCacheResponse | implemented | internal/grokbot/w2_skills.go |
| 166 | ListGrokBotMemoryShards | ListGrokBotMemoryShardsRequest -> ListGrokBotMemoryShardsResponse | implemented | internal/grokbot/v5.go |
| 167 | PutGrokBotMemoryShard | PutGrokBotMemoryShardRequest -> PutGrokBotMemoryShardResponse | implemented | internal/grokbot/w2_memory_automation.go |
| 168 | AdminListGrokBotSessionBoxes | AdminListGrokBotSessionBoxesRequest -> AdminListGrokBotSessionBoxesResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 169 | AdminGetGrokBotSessionBox | AdminGetGrokBotSessionBoxRequest -> AdminGetGrokBotSessionBoxResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 170 | AdminReapGrokBotSessionBoxNow | AdminReapGrokBotSessionBoxNowRequest -> AdminReapGrokBotSessionBoxNowResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 171 | AdminHibernateGrokBotSessionBox | AdminHibernateGrokBotSessionBoxRequest -> AdminHibernateGrokBotSessionBoxResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 172 | AdminForceDeleteGrokBotSessionBox | AdminForceDeleteGrokBotSessionBoxRequest -> AdminForceDeleteGrokBotSessionBoxResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 173 | AdminGetGrokBotAgentDefinition | AdminGetGrokBotAgentDefinitionRequest -> AdminGetGrokBotAgentDefinitionResponse | implemented | internal/grokbot/v5.go |
| 174 | AdminListGrokBotTeamAgents | AdminListGrokBotTeamAgentsRequest -> AdminListGrokBotTeamAgentsResponse | excluded | **team-admin** - Requires team-admin host identity (bulk team sandbox operations and other team admin operations). |
| 175 | AdminDeleteGrokBotAgent | AdminDeleteGrokBotAgentRequest -> AdminDeleteGrokBotAgentResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 176 | AdminRetryGrokBotSlackAppRemoval | AdminRetryGrokBotSlackAppRemovalRequest -> AdminRetryGrokBotSlackAppRemovalResponse | excluded | **admin** - Admin* method (hibernate/restore/recreate/snapshot/session-box/agent-admin operations) that needs admin/host identity; there is no user-callable equivalent in the proto. Whether the server would accept a user token was NOT verified (no live backend calls were made); no UI was built speculatively. |
| 177 | AdminGetGrokBotTeamAgentSharedState | AdminGetGrokBotTeamAgentSharedStateRequest -> AdminGetGrokBotTeamAgentSharedStateResponse | excluded | **team-admin** - Requires team-admin host identity (bulk team sandbox operations and other team admin operations). |

## DashboardService

| # | RPC | Request -> Response | Status | Category/Reason or Go files |
|---|---|---|---|---|
| 1 | CancelSandTrial | CancelSandTrialRequest -> CancelSandTrialResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 2 | CheckHttpMcpStatus | CheckHttpMcpStatusRequest -> CheckHttpMcpStatusResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 3 | ClientAction | ClientActionRequest -> ClientActionResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 4 | CompleteMcpOAuth | CompleteMcpOAuthRequest -> CompleteMcpOAuthResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 5 | DeleteMcpOAuthAccount | DeleteMcpOAuthAccountRequest -> DeleteMcpOAuthAccountResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 6 | DeleteMcpOAuthToken | DeleteMcpOAuthTokenRequest -> DeleteMcpOAuthTokenResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 7 | ExecuteSandMcpTool | ExecuteSandMcpToolRequest -> ExecuteSandMcpToolResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 8 | GetAggregatedUsageEvents | GetAggregatedUsageEventsRequest -> GetAggregatedUsageEventsResponse | implemented | internal/dashboard/events.go |
| 9 | GetAvailableMcpServers | GetAvailableMcpServersRequest -> GetAvailableMcpServersResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 10 | GetCanvasPayload | GetCanvasPayloadRequest -> GetCanvasPayloadResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 11 | GetCurrentPeriodUsage | GetCurrentPeriodUsageRequest -> GetCurrentPeriodUsageResponse | implemented | internal/dashboard/plan_usage.go |
| 12 | GetDailySpendByCategory | GetDailySpendByCategoryRequest -> GetDailySpendByCategoryResponse | implemented | internal/dashboard/daily.go |
| 13 | GetEffectiveUserPlugins | GetEffectiveUserPluginsRequest -> GetEffectiveUserPluginsResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 14 | GetHardLimit | GetHardLimitRequest -> GetHardLimitResponse | implemented | internal/dashboard/hardlimit.go |
| 15 | GetManagedSkills | GetManagedSkillsRequest -> GetManagedSkillsResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 16 | GetMcpConfig | GetMcpConfigRequest -> GetMcpConfigResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 17 | GetMe | GetMeRequest -> GetMeResponse | implemented | internal/dashboard/me.go |
| 18 | GetMonthlyBillingCycle | GetMonthlyBillingCycleRequest -> GetMonthlyBillingCycleResponse | implemented | internal/dashboard/cycle.go |
| 19 | GetPluginMcpConfig | GetPluginMcpConfigRequest -> GetPluginMcpConfigResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 20 | GetSandAccessStatus | GetSandAccessStatusRequest -> GetSandAccessStatusResponse | implemented | internal/dashboard/w3_machines.go |
| 21 | GetSandMachineMessagesEnabled | GetSandMachineMessagesEnabledRequest -> GetSandMachineMessagesEnabledResponse | implemented | internal/dashboard/w3_machines.go |
| 22 | GetSandTrialClaimStatus | GetSandTrialClaimStatusRequest -> GetSandTrialClaimStatusResponse | implemented | internal/dashboard/w3_machines.go |
| 23 | GetSandUsageStatus | GetSandUsageStatusRequest -> GetSandUsageStatusResponse | implemented | internal/dashboard/usage.go |
| 24 | GetTeamAdminSettingsOrEmptyIfNotInTeam | GetTeamAdminSettingsRequest -> GetTeamAdminSettingsResponse | implemented | internal/dashboard/w3_team_admin.go |
| 25 | GetTeamMembers | GetTeamMembersRequest -> GetTeamMembersResponse | implemented | internal/dashboard/w3_teams.go |
| 26 | GetTeamPluginPopularity | GetTeamPluginPopularityRequest -> GetTeamPluginPopularityResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 27 | GetTeams | GetTeamsRequest -> GetTeamsResponse | implemented | internal/dashboard/w3_teams.go |
| 28 | GetUserPrivacyMode | GetUserPrivacyModeRequest -> GetUserPrivacyModeResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 29 | InstallUserPlugin | InstallUserPluginRequest -> InstallUserPluginResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 30 | ListMarketplacePlugins | ListMarketplacePluginsRequest -> ListMarketplacePluginsResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 31 | ListMarketplaces | ListMarketplacesRequest -> ListMarketplacesResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 32 | ListSandMachines | ListSandMachinesRequest -> ListSandMachinesResponse | implemented | internal/dashboard/w3_machines.go |
| 33 | ListSandMcpTools | ListSandMcpToolsRequest -> ListSandMcpToolsResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 34 | ListUserCanvases | ListUserCanvasesRequest -> ListUserCanvasesResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 35 | RegisterSandMachine | RegisterSandMachineRequest -> RegisterSandMachineResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 36 | RenameMcpOAuthAccount | RenameMcpOAuthAccountRequest -> RenameMcpOAuthAccountResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 37 | SetHardLimit | SetHardLimitRequest -> SetHardLimitResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 38 | SetMcpConfig | SetMcpConfigRequest -> SetMcpConfigResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 39 | UninstallUserPlugin | UninstallUserPluginRequest -> UninstallUserPluginResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 40 | UpdateSandMachineLabel | UpdateSandMachineLabelRequest -> UpdateSandMachineLabelResponse | implemented | internal/dashboard/w3_machines.go |
| 41 | UpdateSandMachineLocalToolPermission | UpdateSandMachineLocalToolPermissionRequest -> UpdateSandMachineLocalToolPermissionResponse | deferred | Not in the Wave 3 brief; it sets a local-tool permission and is arguably the same class as local-tool-permission resolution, so it needs an explicit decision before being built. |
| 42 | UpdateSandMachineMessagesEnabled | UpdateSandMachineMessagesEnabledRequest -> UpdateSandMachineMessagesEnabledResponse | implemented | internal/dashboard/w3_machines.go |
| 43 | UpdateUserName | UpdateUserNameRequest -> UpdateUserNameResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 44 | UpdateUserPluginInstall | UpdateUserPluginInstallRequest -> UpdateUserPluginInstallResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |
| 45 | ValidateMcpOAuthTokens | ValidateMcpOAuthTokensRequest -> ValidateMcpOAuthTokensResponse | deferred | Not in the Wave 3 brief scope; no code written. Candidate for a later wave. |

## Notes

- EnsureSandBox and PresignSandBoxStoreWrites were implemented before Wave 3.
- Wave 3 commands reference the README.
- Hibernate/restore have no user-callable RPC in the proto (only Admin* ones).
