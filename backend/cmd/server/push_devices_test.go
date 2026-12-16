package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestPushDeviceRegistrationIsAuthenticatedAndAccountScoped(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	status, result := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"push@example.invalid","password":"test-only-password-123!"}`)
	if status != http.StatusCreated {
		t.Fatalf("register: %d", status)
	}
	var token string
	var user struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(result["token"], &token) != nil || json.Unmarshal(result["user"], &user) != nil || token == "" || user.ID == "" {
		t.Fatal("invalid registration")
	}
	const path = "/api/v1/push/devices"
	const body = `{"token":"aabbccdd","environment":"sandbox"}`
	status, _ = reminderRequest(t, base, "POST", path, "", body)
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: %d", status)
	}
	status, _ = reminderRequest(t, base, "POST", path, token, body)
	if status != http.StatusOK {
		t.Fatalf("register device: %d", status)
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var owner, environment string
	if err := db.QueryRow(`SELECT user_id::text, environment FROM push_devices WHERE token = $1`, "aabbccdd").Scan(&owner, &environment); err != nil {
		t.Fatal(err)
	}
	if owner != user.ID || environment != "sandbox" {
		t.Fatal(fmt.Sprintf("wrong device owner or environment: %s %s", owner, environment))
	}
}

func TestPushDeviceCannotBeClaimedByAnotherAccountAndLogoutRemovesIt(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	register := func(email string) string {
		t.Helper()
		status, data := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", fmt.Sprintf(`{"email":%q,"password":"test-only-password-123!"}`, email))
		var token string
		if status != 201 || json.Unmarshal(data["token"], &token) != nil || token == "" {
			t.Fatal("registration failed")
		}
		return token
	}
	a, b := register("push-a@example.invalid"), register("push-b@example.invalid")
	const path, body = "/api/v1/push/devices", `{"token":"aabbccdd","environment":"production"}`
	if status, _ := reminderRequest(t, base, "POST", path, a, body); status != 200 {
		t.Fatalf("first registration: %d", status)
	}
	if status, _ := reminderRequest(t, base, "POST", path, b, body); status != 409 {
		t.Fatalf("cross-account claim: %d", status)
	}
	if status, _ := reminderRequest(t, base, "POST", "/api/v1/auth/logout", a, ""); status != 200 {
		t.Fatalf("logout: %d", status)
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM push_devices`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("device after logout: count=%d err=%v", count, err)
	}
	if status, _ := reminderRequest(t, base, "POST", path, b, body); status != 200 {
		t.Fatalf("registration after logout: %d", status)
	}
}

func TestPushDeviceDisableOnlyRemovesCurrentSessionDevice(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	register := func(email string) string {
		t.Helper()
		status, data := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", fmt.Sprintf(`{"email":%q,"password":"test-only-password-123!"}`, email))
		var token string
		if status != 201 || json.Unmarshal(data["token"], &token) != nil || token == "" {
			t.Fatal("registration failed")
		}
		return token
	}
	a, b := register("disable-a@example.invalid"), register("disable-b@example.invalid")
	const path, body = "/api/v1/push/devices", `{"token":"aabbccdd","environment":"production"}`
	if status, _ := reminderRequest(t, base, "POST", path, a, body); status != 200 {
		t.Fatalf("registration: %d", status)
	}
	if status, _ := reminderRequest(t, base, "DELETE", path, b, body); status != 200 {
		t.Fatalf("foreign disable: %d", status)
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM push_devices`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("foreign disable changed device: count=%d err=%v", count, err)
	}
	if status, _ := reminderRequest(t, base, "DELETE", path, a, body); status != 200 {
		t.Fatalf("owner disable: %d", status)
	}
	if err := db.QueryRow(`SELECT count(*) FROM push_devices`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("device still present: count=%d err=%v", count, err)
	}
}

func TestExpiredSessionDeviceBlocksDifferentAccount(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	register := func(email string) (string, string) {
		t.Helper()
		status, data := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", fmt.Sprintf(`{"email":%q,"password":"test-only-password-123!"}`, email))
		var token string
		var user struct {
			ID string `json:"id"`
		}
		if status != 201 || json.Unmarshal(data["token"], &token) != nil || json.Unmarshal(data["user"], &user) != nil {
			t.Fatal("registration failed")
		}
		return token, user.ID
	}
	a, owner := register("expired-a@example.invalid")
	b, _ := register("expired-b@example.invalid")
	const path, body = "/api/v1/push/devices", `{"token":"aabbccdd","environment":"production"}`
	if status, _ := reminderRequest(t, base, "POST", path, a, body); status != 200 {
		t.Fatalf("initial registration: %d", status)
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE sessions SET expires_at=now()-interval '1 second' WHERE user_id=$1`, owner); err != nil {
		t.Fatal(err)
	}
	if status, _ := reminderRequest(t, base, "POST", path, b, body); status != 409 {
		t.Fatalf("expired device reservation: %d", status)
	}
}
