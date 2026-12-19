package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// Only reminders due after verified remote opt-in can leave the server.
func enqueueDuePushes(ctx context.Context, db *sql.DB, env string) error {
	_, err := db.ExecContext(ctx, `WITH due AS MATERIALIZED (
		SELECT r.id,r.revision,n AS occurrence,d.token,d.environment,d.session_hash
		FROM reminders r
		JOIN push_devices d ON d.user_id=r.user_id
		JOIN sessions s ON s.token_hash=d.session_hash AND s.user_id=d.user_id
		CROSS JOIN LATERAL due_push_occurrences(r.due_at,r.monthly,now()) n
		WHERE s.expires_at > now() AND ($1='' OR d.environment=$1)
		AND d.remote_since <= reminder_occurrence(r.due_at,n)
		ORDER BY d.token,d.environment,r.id FOR UPDATE OF d
	)
	INSERT INTO push_queue(reminder_id,revision,occurrence,token,environment,session_hash)
	SELECT id,revision,occurrence,token,environment,session_hash FROM due
	ON CONFLICT (reminder_id,revision,occurrence,token,environment) DO UPDATE
	SET session_hash=EXCLUDED.session_hash,claimed_at=NULL,claim_generation=push_queue.claim_generation+1
	WHERE push_queue.started_at IS NULL AND push_queue.session_hash<>EXCLUDED.session_hash`, env)
	return err
}

type pushClaim struct {
	reminderID, token, environment, sessionHash string
	revision                                    int64
	generation                                  int64
	occurrence                                  int
}

// Never retry a started send: APNs may have accepted it before a connection failure.
func claimDuePush(ctx context.Context, db *sql.DB, env string) (*pushClaim, error) {
	var claim pushClaim
	err := db.QueryRowContext(ctx, `WITH candidate AS (
		SELECT q.reminder_id,q.revision,q.occurrence,q.token,q.environment
		FROM push_queue q
		JOIN reminders r ON r.id=q.reminder_id AND r.revision=q.revision
		JOIN push_devices d ON d.token=q.token AND d.environment=q.environment AND d.session_hash=q.session_hash AND d.user_id=r.user_id
		JOIN sessions s ON s.token_hash=q.session_hash AND s.user_id=r.user_id
		WHERE ($1='' OR d.environment=$1) AND d.remote_since <= reminder_occurrence(r.due_at,q.occurrence)
		AND q.started_at IS NULL AND (q.claimed_at IS NULL OR q.claimed_at < now()-interval '30 seconds') AND s.expires_at > now() AND reminder_occurrence(r.due_at,q.occurrence) BETWEEN now()-interval '5 minutes' AND now()
		ORDER BY q.created_at,q.reminder_id,q.token
		FOR UPDATE OF q SKIP LOCKED LIMIT 1
	)
	UPDATE push_queue q SET claimed_at=now(),claim_generation=q.claim_generation+1 FROM candidate c
	WHERE q.reminder_id=c.reminder_id AND q.revision=c.revision AND q.occurrence=c.occurrence AND q.token=c.token AND q.environment=c.environment
	RETURNING q.reminder_id,q.revision,q.token,q.environment,q.session_hash,q.claim_generation,q.occurrence`, env).Scan(&claim.reminderID, &claim.revision, &claim.token, &claim.environment, &claim.sessionHash, &claim.generation, &claim.occurrence)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &claim, nil
}

func beginPushAttempt(ctx context.Context, db *sql.DB, claim pushClaim) (bool, error) {
	result, err := db.ExecContext(ctx, `WITH started AS (
		UPDATE push_queue q SET started_at=now()
		FROM reminders r,push_devices d,sessions s
		WHERE q.reminder_id=$1 AND q.revision=$2 AND q.token=$3 AND q.environment=$4 AND q.session_hash=$5
		AND q.claim_generation=$6 AND q.occurrence=$7 AND q.started_at IS NULL AND q.claimed_at >= now()-interval '30 seconds'
		AND r.id=q.reminder_id AND r.revision=q.revision AND reminder_occurrence(r.due_at,q.occurrence) BETWEEN now()-interval '5 minutes' AND now()
		AND d.remote_since <= reminder_occurrence(r.due_at,q.occurrence)
		AND d.token=q.token AND d.environment=q.environment AND d.session_hash=q.session_hash AND d.user_id=r.user_id
		AND s.token_hash=q.session_hash AND s.user_id=r.user_id AND s.expires_at > now()
		RETURNING q.reminder_id,q.revision,q.token,q.environment,q.session_hash,q.claim_generation,q.occurrence
	)
	INSERT INTO push_receipts(reminder_id,revision,token_hash,environment,session_hash,claim_generation,occurrence)
	SELECT reminder_id,revision,encode(sha256(convert_to(token,'UTF8')),'hex'),environment,session_hash,claim_generation,occurrence FROM started
	ON CONFLICT DO NOTHING`,
		claim.reminderID, claim.revision, claim.token, claim.environment, claim.sessionHash, claim.generation, claim.occurrence)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

func finishPushAttempt(ctx context.Context, db *sql.DB, claim pushClaim, status int, sendErr error) (bool, error) {
	outcome := "unknown"
	if sendErr == nil && status == 200 {
		outcome = "accepted"
	}
	if sendErr == nil && status >= 400 && status < 500 {
		outcome = "rejected"
	}
	var recorded bool
	err := db.QueryRowContext(ctx, `WITH queue_result AS (
		UPDATE push_queue SET outcome=$7,response_status=NULLIF($8,0)
		WHERE reminder_id=$1 AND revision=$2 AND token=$3 AND environment=$4 AND session_hash=$5
		AND claim_generation=$6 AND occurrence=$9 AND started_at IS NOT NULL AND outcome IS NULL RETURNING 1
	), receipt_result AS (
		UPDATE push_receipts SET outcome=$7,response_status=NULLIF($8,0)
		WHERE reminder_id=$1 AND revision=$2 AND token_hash=encode(sha256(convert_to($3::text,'UTF8')),'hex')
		AND environment=$4 AND session_hash=$5 AND claim_generation=$6 AND occurrence=$9 AND outcome IS NULL RETURNING 1
	)
	SELECT EXISTS(SELECT 1 FROM queue_result UNION ALL SELECT 1 FROM receipt_result)`,
		claim.reminderID, claim.revision, claim.token, claim.environment, claim.sessionHash, claim.generation, outcome, status, claim.occurrence).Scan(&recorded)
	if err != nil {
		return false, err
	}
	return recorded, nil
}

func sendClaim(ctx context.Context, db *sql.DB, client *http.Client, providerToken string, claim *pushClaim) error {
	started, err := beginPushAttempt(ctx, db, *claim)
	if err != nil || !started {
		return err
	}
	// ponytail: this holds database locks during network I/O; bound concurrency and review operational impact before enabling.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var valid int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM push_queue q
		JOIN reminders r ON r.id=q.reminder_id AND r.revision=q.revision
		JOIN push_devices d ON d.token=q.token AND d.environment=q.environment AND d.session_hash=q.session_hash AND d.user_id=r.user_id
		JOIN sessions s ON s.token_hash=q.session_hash AND s.user_id=r.user_id
		WHERE q.reminder_id=$1 AND q.revision=$2 AND q.token=$3 AND q.environment=$4 AND q.session_hash=$5
		AND d.remote_since <= reminder_occurrence(r.due_at,q.occurrence)
		AND q.claim_generation=$6 AND q.occurrence=$7 AND q.started_at IS NOT NULL AND s.expires_at > clock_timestamp()
		AND reminder_occurrence(r.due_at,q.occurrence) BETWEEN clock_timestamp()-interval '5 minutes' AND clock_timestamp()
		FOR SHARE OF s,r FOR UPDATE OF d`, claim.reminderID, claim.revision, claim.token, claim.environment, claim.sessionHash, claim.generation, claim.occurrence).Scan(&valid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	status, sendErr := sendAPNS(ctx, client, claim.environment, claim.token, providerToken)
	// APNs 410 retires this registration only. Keep the device locked until
	// removal so a concurrent re-registration cannot be deleted by a late reply.
	var releaseErr error
	if status == http.StatusGone && sendErr == nil {
		_, releaseErr = tx.ExecContext(ctx, `WITH retired AS (DELETE FROM push_devices
			WHERE token=$1 AND environment=$2 AND session_hash=$3 AND remote_since IS NOT NULL RETURNING session_hash)
			INSERT INTO push_recovery SELECT session_hash FROM retired ON CONFLICT DO NOTHING`, claim.token, claim.environment, claim.sessionHash)
		if releaseErr == nil {
			releaseErr = tx.Commit()
		} else {
			_ = tx.Rollback()
		}
	} else {
		releaseErr = tx.Rollback()
	}
	finishCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	recorded, err := finishPushAttempt(finishCtx, db, *claim, status, sendErr)
	if err != nil {
		return err
	}
	if !recorded {
		return errors.New("push outcome not recorded")
	}
	if releaseErr != nil && !errors.Is(releaseErr, sql.ErrTxDone) {
		return releaseErr
	}
	return sendErr
}
