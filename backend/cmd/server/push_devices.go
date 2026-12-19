package main

import (
	"encoding/hex"
	"net/http"
	"strings"
)

func (a *server) registerPushDevice(w http.ResponseWriter, r *http.Request, s session) {
	var in struct {
		Token       string `json:"token"`
		Environment string `json:"environment"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Token = strings.ToLower(in.Token)
	if len(in.Token) < 2 || len(in.Token) > 512 || len(in.Token)%2 != 0 || (in.Environment != "sandbox" && in.Environment != "production") {
		fail(w, 400, "Thiết bị không hợp lệ.")
		return
	}
	if _, err := hex.DecodeString(in.Token); err != nil {
		fail(w, 400, "Thiết bị không hợp lệ.")
		return
	}
	if r.Method == http.MethodDelete {
		if _, err := a.db.ExecContext(r.Context(), `DELETE FROM push_devices WHERE token=$1 AND environment=$2 AND user_id=$3 AND session_hash=$4`, in.Token, in.Environment, s.user.ID, s.hash); err != nil {
			fail(w, 500, "Không thể hủy đăng ký thiết bị.")
			return
		}
		response(w, 200, map[string]bool{"ok": true})
		return
	}
	result, err := a.db.ExecContext(r.Context(), `INSERT INTO push_devices(token,environment,user_id,session_hash) VALUES($1,$2,$3,$4)
		ON CONFLICT (token,environment) DO UPDATE SET session_hash=EXCLUDED.session_hash WHERE push_devices.user_id=EXCLUDED.user_id AND push_devices.remote_since IS NULL`, in.Token, in.Environment, s.user.ID, s.hash)
	if err != nil {
		fail(w, 500, "Không thể đăng ký thiết bị.")
		return
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		fail(w, 409, "Thiết bị đã được liên kết với tài khoản khác.")
		return
	}
	response(w, 200, map[string]bool{"ok": true})
}
