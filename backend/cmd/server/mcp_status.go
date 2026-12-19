package main

import "net/http"

func (a *server) mcpOAuthStatus(w http.ResponseWriter, r *http.Request, s session) {
	origin := oauthOrigin()
	var count, writers int
	if err := a.db.QueryRowContext(r.Context(), `SELECT COUNT(*),
 COUNT(*) FILTER (WHERE $2 = ANY(string_to_array(scope, ' '))) FROM mcp_oauth_tokens
 WHERE user_id=$1 AND (access_expires_at>now() OR refresh_expires_at>now())`, s.user.ID, oauthWriteScope).Scan(&count, &writers); err != nil {
		fail(w, 500, "Không thể đọc trạng thái OAuth.")
		return
	}
	response(w, 200, map[string]any{"configured": origin != "", "endpoint": oauthResource(),
		"authorizedConnections": count, "writeConnections": writers, "oauthIssuer": origin})
}
