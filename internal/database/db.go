package database

import (
	"database/sql"
	"fmt"
	"time"

	"googleads-integration/internal/models"

	_ "modernc.org/sqlite"
)

type DB struct {
	conn *sql.DB
}

func New(dbPath string) (*DB, error) {
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	conn.SetMaxOpenConns(1)

	db := &DB{conn: conn}
	if err := db.migrate(); err != nil {
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	return db, nil
}

func (db *DB) Close() error {
	return db.conn.Close()
}

func (db *DB) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS google_auth (
		id INTEGER PRIMARY KEY,
		access_token TEXT NOT NULL,
		refresh_token TEXT NOT NULL,
		token_expiry DATETIME NOT NULL,
		customer_id TEXT NOT NULL DEFAULT '',
		manager_customer_id TEXT NOT NULL DEFAULT ''
	);

	CREATE TABLE IF NOT EXISTS contacts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL DEFAULT '',
		email TEXT NOT NULL DEFAULT '',
		phone TEXT NOT NULL DEFAULT '',
		gclid TEXT NOT NULL DEFAULT '',
		lead_source TEXT NOT NULL DEFAULT '',
		lead_id TEXT NOT NULL DEFAULT '',
		campaign_id TEXT NOT NULL DEFAULT '',
		adgroup_id TEXT NOT NULL DEFAULT '',
		utm_source TEXT NOT NULL DEFAULT '',
		utm_medium TEXT NOT NULL DEFAULT '',
		utm_campaign TEXT NOT NULL DEFAULT '',
		utm_term TEXT NOT NULL DEFAULT '',
		utm_content TEXT NOT NULL DEFAULT '',
		deal_stage TEXT NOT NULL DEFAULT 'new',
		conversion_uploaded BOOLEAN NOT NULL DEFAULT FALSE,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS conversion_actions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		resource_name TEXT NOT NULL UNIQUE
	);

	CREATE TABLE IF NOT EXISTS event_mappings (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		trigger_stage TEXT NOT NULL,
		conversion_action_id INTEGER NOT NULL,
		default_value REAL NOT NULL DEFAULT 0,
		currency TEXT NOT NULL DEFAULT 'USD',
		enabled BOOLEAN NOT NULL DEFAULT TRUE,
		FOREIGN KEY (conversion_action_id) REFERENCES conversion_actions(id),
		UNIQUE(trigger_stage)
	);
	`
	if _, err := db.conn.Exec(schema); err != nil {
		return err
	}
	// Add manager_customer_id column to existing databases that predate this migration.
	// SQLite has no "ADD COLUMN IF NOT EXISTS" so we ignore the "duplicate column" error.
	_, _ = db.conn.Exec(`ALTER TABLE google_auth ADD COLUMN manager_customer_id TEXT NOT NULL DEFAULT ''`)
	return nil
}

// --- Google Auth ---

func (db *DB) SaveAuth(auth *models.GoogleAuth) error {
	_, err := db.conn.Exec(`
		INSERT INTO google_auth (id, access_token, refresh_token, token_expiry, customer_id, manager_customer_id)
		VALUES (1, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			access_token = excluded.access_token,
			refresh_token = excluded.refresh_token,
			token_expiry = excluded.token_expiry,
			customer_id = excluded.customer_id,
			manager_customer_id = excluded.manager_customer_id
	`, auth.AccessToken, auth.RefreshToken, auth.TokenExpiry, auth.CustomerID, auth.ManagerCustomerID)
	return err
}

func (db *DB) GetAuth() (*models.GoogleAuth, error) {
	auth := &models.GoogleAuth{}
	err := db.conn.QueryRow(`
		SELECT id, access_token, refresh_token, token_expiry, customer_id, manager_customer_id
		FROM google_auth WHERE id = 1
	`).Scan(&auth.ID, &auth.AccessToken, &auth.RefreshToken, &auth.TokenExpiry, &auth.CustomerID, &auth.ManagerCustomerID)
	if err != nil {
		return nil, err
	}
	return auth, nil
}

func (db *DB) DeleteAuth() error {
	_, err := db.conn.Exec(`DELETE FROM google_auth WHERE id = 1`)
	return err
}

func (db *DB) UpdateAuthTokens(accessToken string, expiry time.Time) error {
	_, err := db.conn.Exec(`
		UPDATE google_auth SET access_token = ?, token_expiry = ? WHERE id = 1
	`, accessToken, expiry)
	return err
}

// --- Contacts ---

func (db *DB) CreateContact(c *models.Contact) (int64, error) {
	result, err := db.conn.Exec(`
		INSERT INTO contacts (name, email, phone, gclid, lead_source, lead_id, campaign_id, adgroup_id,
			utm_source, utm_medium, utm_campaign, utm_term, utm_content, deal_stage)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, c.Name, c.Email, c.Phone, c.GCLID, c.LeadSource, c.LeadID, c.CampaignID, c.AdGroupID,
		c.UTMSource, c.UTMMedium, c.UTMCampaign, c.UTMTerm, c.UTMContent, c.DealStage)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (db *DB) GetContact(id int64) (*models.Contact, error) {
	c := &models.Contact{}
	err := db.conn.QueryRow(`
		SELECT id, name, email, phone, gclid, lead_source, lead_id, campaign_id, adgroup_id,
			utm_source, utm_medium, utm_campaign, utm_term, utm_content,
			deal_stage, conversion_uploaded, created_at
		FROM contacts WHERE id = ?
	`, id).Scan(
		&c.ID, &c.Name, &c.Email, &c.Phone, &c.GCLID, &c.LeadSource, &c.LeadID,
		&c.CampaignID, &c.AdGroupID, &c.UTMSource, &c.UTMMedium, &c.UTMCampaign,
		&c.UTMTerm, &c.UTMContent, &c.DealStage, &c.ConversionUploaded, &c.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (db *DB) ListContacts() ([]models.Contact, error) {
	rows, err := db.conn.Query(`
		SELECT id, name, email, phone, gclid, lead_source, lead_id, campaign_id, adgroup_id,
			utm_source, utm_medium, utm_campaign, utm_term, utm_content,
			deal_stage, conversion_uploaded, created_at
		FROM contacts ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var contacts []models.Contact
	for rows.Next() {
		var c models.Contact
		if err := rows.Scan(
			&c.ID, &c.Name, &c.Email, &c.Phone, &c.GCLID, &c.LeadSource, &c.LeadID,
			&c.CampaignID, &c.AdGroupID, &c.UTMSource, &c.UTMMedium, &c.UTMCampaign,
			&c.UTMTerm, &c.UTMContent, &c.DealStage, &c.ConversionUploaded, &c.CreatedAt,
		); err != nil {
			return nil, err
		}
		contacts = append(contacts, c)
	}
	return contacts, rows.Err()
}

func (db *DB) UpdateDealStage(id int64, stage string) error {
	result, err := db.conn.Exec(`UPDATE contacts SET deal_stage = ? WHERE id = ?`, stage, id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("contact %d not found", id)
	}
	return nil
}

func (db *DB) MarkConversionUploaded(id int64) error {
	_, err := db.conn.Exec(`UPDATE contacts SET conversion_uploaded = TRUE WHERE id = ?`, id)
	return err
}

// --- Conversion Actions ---

func (db *DB) CreateConversionAction(a *models.ConversionAction) (int64, error) {
	result, err := db.conn.Exec(`
		INSERT INTO conversion_actions (name, resource_name) VALUES (?, ?)
	`, a.Name, a.ResourceName)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (db *DB) ListConversionActions() ([]models.ConversionAction, error) {
	rows, err := db.conn.Query(`SELECT id, name, resource_name FROM conversion_actions ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var actions []models.ConversionAction
	for rows.Next() {
		var a models.ConversionAction
		if err := rows.Scan(&a.ID, &a.Name, &a.ResourceName); err != nil {
			return nil, err
		}
		actions = append(actions, a)
	}
	return actions, rows.Err()
}

func (db *DB) GetConversionAction(id int64) (*models.ConversionAction, error) {
	a := &models.ConversionAction{}
	err := db.conn.QueryRow(`SELECT id, name, resource_name FROM conversion_actions WHERE id = ?`, id).
		Scan(&a.ID, &a.Name, &a.ResourceName)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (db *DB) DeleteConversionAction(id int64) error {
	_, err := db.conn.Exec(`DELETE FROM conversion_actions WHERE id = ?`, id)
	return err
}

// --- Event Mappings ---

func (db *DB) CreateEventMapping(m *models.EventMapping) (int64, error) {
	result, err := db.conn.Exec(`
		INSERT INTO event_mappings (trigger_stage, conversion_action_id, default_value, currency, enabled)
		VALUES (?, ?, ?, ?, TRUE)
	`, m.TriggerStage, m.ConversionActionID, m.DefaultValue, m.Currency)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (db *DB) ListEventMappings() ([]models.EventMapping, error) {
	rows, err := db.conn.Query(`
		SELECT em.id, em.trigger_stage, em.conversion_action_id,
			ca.name, ca.resource_name,
			em.default_value, em.currency, em.enabled
		FROM event_mappings em
		JOIN conversion_actions ca ON ca.id = em.conversion_action_id
		ORDER BY em.trigger_stage
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var mappings []models.EventMapping
	for rows.Next() {
		var m models.EventMapping
		if err := rows.Scan(
			&m.ID, &m.TriggerStage, &m.ConversionActionID,
			&m.ConversionActionName, &m.ResourceName,
			&m.DefaultValue, &m.Currency, &m.Enabled,
		); err != nil {
			return nil, err
		}
		mappings = append(mappings, m)
	}
	return mappings, rows.Err()
}

// GetEventMappingByStage finds an enabled mapping for a specific deal stage.
func (db *DB) GetEventMappingByStage(stage string) (*models.EventMapping, error) {
	m := &models.EventMapping{}
	err := db.conn.QueryRow(`
		SELECT em.id, em.trigger_stage, em.conversion_action_id,
			ca.name, ca.resource_name,
			em.default_value, em.currency, em.enabled
		FROM event_mappings em
		JOIN conversion_actions ca ON ca.id = em.conversion_action_id
		WHERE em.trigger_stage = ? AND em.enabled = TRUE
	`, stage).Scan(
		&m.ID, &m.TriggerStage, &m.ConversionActionID,
		&m.ConversionActionName, &m.ResourceName,
		&m.DefaultValue, &m.Currency, &m.Enabled,
	)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (db *DB) DeleteEventMapping(id int64) error {
	_, err := db.conn.Exec(`DELETE FROM event_mappings WHERE id = ?`, id)
	return err
}

func (db *DB) ToggleEventMapping(id int64, enabled bool) error {
	_, err := db.conn.Exec(`UPDATE event_mappings SET enabled = ? WHERE id = ?`, enabled, id)
	return err
}
