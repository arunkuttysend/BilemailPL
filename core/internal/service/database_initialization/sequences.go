package database_initialization

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
)

func init() {

	registerHandler(func() {
		sequenceSQLList := []string{

			`CREATE TABLE IF NOT EXISTS bm_sequences (
                id SERIAL PRIMARY KEY,
                name VARCHAR(255) NOT NULL,
                status VARCHAR(20) NOT NULL DEFAULT 'draft', -- draft/active/paused/archived
                from_address VARCHAR(320) NOT NULL DEFAULT '',
                from_name VARCHAR(255) NOT NULL DEFAULT '',
                sending_window TEXT NOT NULL DEFAULT '', -- JSON: weekdays + hour range; blank means always open
                timezone_mode VARCHAR(10) NOT NULL DEFAULT 'account', -- account/lead
                timezone VARCHAR(64) NOT NULL DEFAULT 'UTC', -- IANA zone used when timezone_mode=account
                daily_limit INTEGER NOT NULL DEFAULT 0, -- 0 means unlimited
                stop_on_reply SMALLINT NOT NULL DEFAULT 1,
                track_open SMALLINT NOT NULL DEFAULT 0, -- off by default; open pixels hurt cold-email deliverability
                track_click SMALLINT NOT NULL DEFAULT 0,
                group_id INTEGER NOT NULL DEFAULT 0,
                create_time INTEGER NOT NULL DEFAULT EXTRACT(EPOCH FROM NOW()),
                update_time INTEGER NOT NULL DEFAULT EXTRACT(EPOCH FROM NOW())
            )`,

			`CREATE TABLE IF NOT EXISTS bm_sequence_steps (
                id SERIAL PRIMARY KEY,
                sequence_id INTEGER NOT NULL,
                step_order INTEGER NOT NULL, -- 1-based
                channel VARCHAR(20) NOT NULL DEFAULT 'email',
                delay_days INTEGER NOT NULL DEFAULT 0, -- wait after the previous step
                delay_hours INTEGER NOT NULL DEFAULT 0,
                subject TEXT NOT NULL DEFAULT '', -- blank means reply inside the existing thread
                body TEXT NOT NULL DEFAULT '',
                template_id INTEGER NOT NULL DEFAULT 0,
                variant_group VARCHAR(64) NOT NULL DEFAULT '',
                step_condition TEXT NOT NULL DEFAULT '', -- JSON predicate gating this step
                plain_text SMALLINT NOT NULL DEFAULT 0,
                create_time INTEGER NOT NULL DEFAULT EXTRACT(EPOCH FROM NOW()),
                update_time INTEGER NOT NULL DEFAULT EXTRACT(EPOCH FROM NOW()),
                FOREIGN KEY (sequence_id) REFERENCES bm_sequences(id) ON DELETE CASCADE,
                UNIQUE(sequence_id, step_order, variant_group)
            )`,

			`CREATE TABLE IF NOT EXISTS bm_sequence_enrollments (
                id SERIAL PRIMARY KEY,
                sequence_id INTEGER NOT NULL,
                contact_id INTEGER NOT NULL,
                email VARCHAR(320) NOT NULL,
                current_step INTEGER NOT NULL DEFAULT 0, -- step_order last sent; 0 before the first send
                next_run_at INTEGER NOT NULL DEFAULT 0,
                status VARCHAR(20) NOT NULL DEFAULT 'pending', -- see service/sequences/flow.go
                thread_message_id TEXT NOT NULL DEFAULT '', -- Message-ID of step 1, threads the follow-ups
                last_task_id INTEGER NOT NULL DEFAULT 0,
                last_error TEXT NOT NULL DEFAULT '',
                failure_count INTEGER NOT NULL DEFAULT 0,
                create_time INTEGER NOT NULL DEFAULT EXTRACT(EPOCH FROM NOW()),
                update_time INTEGER NOT NULL DEFAULT EXTRACT(EPOCH FROM NOW()),
                FOREIGN KEY (sequence_id) REFERENCES bm_sequences(id) ON DELETE CASCADE,
                -- a contact may only run through a given sequence once
                UNIQUE(sequence_id, contact_id)
            )`,

			`CREATE INDEX IF NOT EXISTS idx_bm_sequence_steps_sequence ON bm_sequence_steps(sequence_id, step_order)`,
			`CREATE INDEX IF NOT EXISTS idx_bm_sequence_enrollments_sequence ON bm_sequence_enrollments(sequence_id)`,
			`CREATE INDEX IF NOT EXISTS idx_bm_sequence_enrollments_contact ON bm_sequence_enrollments(contact_id)`,
			`CREATE INDEX IF NOT EXISTS idx_bm_sequence_enrollments_email ON bm_sequence_enrollments(email)`,
			// The scheduler's hot query: due, active enrollments in run order.
			`CREATE INDEX IF NOT EXISTS idx_bm_sequence_enrollments_due ON bm_sequence_enrollments(status, next_run_at)`,
			// Reply matching walks back from a thread's Message-ID.
			`CREATE INDEX IF NOT EXISTS idx_bm_sequence_enrollments_thread ON bm_sequence_enrollments(thread_message_id)`,
		}

		for _, sql := range sequenceSQLList {
			_, err := g.DB().Exec(context.Background(), sql)
			if err != nil {
				g.Log().Error(context.Background(), "Failed to execute sequence SQL:", err, sql)
				return
			}
		}

		// recipient_info rows created by a sequence point back at the enrollment
		// that produced them, so sends, opens and replies can be attributed to a
		// step rather than only to a task.
		_ = AddColumnIfNotExists("recipient_info", "enrollment_id", "INTEGER", "0", true)
		_ = AddColumnIfNotExists("recipient_info", "step_id", "INTEGER", "0", true)
	})
}
