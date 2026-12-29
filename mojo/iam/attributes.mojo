/// Opt in to the versioned service authorization inventory.
attribute protected: Bool
/// public, flow, self, admin, delegated, resource or resolver.
attribute access: String
/// none, activation, challenge, session, pat or task. Only delegated methods accept task.
attribute credential: String
/// Fixed resource/action or registered resolver, flow or administrative rule.
attribute requirement: String
/// Previous full RPC path for explicit compatibility reviews.
attribute renamed_from: String
/// Stable field key in the trusted catalog. An unannotated field is closed by default.
attribute field: String
/// Comma-separated execution capabilities for a managed RPC.
attribute capabilities: String
/// Versioned application mapping for dynamic Object columns.
attribute dynamic: String
