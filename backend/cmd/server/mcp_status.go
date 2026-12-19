package main

import "net/http"

func (a *server) mcpOAuthStatus(w http.ResponseWriter, r *http.Request, s session) {
	origin := oauthOrigin()
	var count, writers, reminders int
	if err := a.db.QueryRowContext(r.Context(), `SELECT COUNT(*),
 COUNT(*) FILTER (WHERE $2 = ANY(string_to_array(scope, ' '))),
 COUNT(*) FILTER (WHERE $3 = ANY(string_to_array(scope, ' '))) FROM mcp_oauth_tokens
 WHERE user_id=$1 AND (access_expires_at>now() OR refresh_expires_at>now())`, s.user.ID, oauthWriteScope, oauthReminderScope).Scan(&count, &writers, &reminders); err != nil {
		fail(w, 500, "Không thể đọc trạng thái OAuth.")
		return
	}
	catalog := map[string][]string{}
	for _, raw := range mcpTools() {
		name := raw.(map[string]any)["name"].(string)
		access := mcpAccess(name)
		catalog[access] = append(catalog[access], mcpTitles[name])
	}
	response(w, 200, map[string]any{"catalog": catalog, "configured": origin != "", "endpoint": oauthResource(),
		"authorizedConnections": count, "writeConnections": writers, "reminderConnections": reminders, "oauthIssuer": origin})
}
