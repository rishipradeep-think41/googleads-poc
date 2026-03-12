package models

import "time"

type Contact struct {
	ID                 int64     `json:"id"`
	Name               string    `json:"name"`
	Email              string    `json:"email"`
	Phone              string    `json:"phone,omitempty"`
	GCLID              string    `json:"gclid,omitempty"`
	LeadSource         string    `json:"lead_source"`
	LeadID             string    `json:"lead_id,omitempty"`
	CampaignID         string    `json:"campaign_id,omitempty"`
	AdGroupID          string    `json:"adgroup_id,omitempty"`
	UTMSource          string    `json:"utm_source,omitempty"`
	UTMMedium          string    `json:"utm_medium,omitempty"`
	UTMCampaign        string    `json:"utm_campaign,omitempty"`
	UTMTerm            string    `json:"utm_term,omitempty"`
	UTMContent         string    `json:"utm_content,omitempty"`
	DealStage          string    `json:"deal_stage"`
	ConversionUploaded bool      `json:"conversion_uploaded"`
	CreatedAt          time.Time `json:"created_at"`
}

type GoogleAuth struct {
	ID                int64     `json:"id"`
	AccessToken       string    `json:"access_token"`
	RefreshToken      string    `json:"refresh_token"`
	TokenExpiry       time.Time `json:"token_expiry"`
	CustomerID        string    `json:"customer_id"`
	ManagerCustomerID string    `json:"manager_customer_id"`
}

// ConversionAction represents a Google Ads conversion action (type UPLOAD_CLICKS).
// The ResourceName is the full path: "customers/{custId}/conversionActions/{actionId}"
type ConversionAction struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	ResourceName string `json:"resource_name"`
}

// EventMapping links a CRM deal stage to a Google Ads conversion action.
// When a contact reaches TriggerStage, a conversion is uploaded automatically.
type EventMapping struct {
	ID                   int64   `json:"id"`
	TriggerStage         string  `json:"trigger_stage"`
	ConversionActionID   int64   `json:"conversion_action_id"`
	ConversionActionName string  `json:"conversion_action_name,omitempty"`
	ResourceName         string  `json:"resource_name,omitempty"`
	DefaultValue         float64 `json:"default_value"`
	Currency             string  `json:"currency"`
	Enabled              bool    `json:"enabled"`
}

// --- Request / Response types ---

type WebsiteLeadRequest struct {
	Name        string `json:"name"`
	Email       string `json:"email"`
	Phone       string `json:"phone,omitempty"`
	GCLID       string `json:"gclid,omitempty"`
	UTMSource   string `json:"utm_source,omitempty"`
	UTMMedium   string `json:"utm_medium,omitempty"`
	UTMCampaign string `json:"utm_campaign,omitempty"`
	UTMTerm     string `json:"utm_term,omitempty"`
	UTMContent  string `json:"utm_content,omitempty"`
}

type GoogleLeadColumn struct {
	ColumnName  string `json:"column_name"`   // human label, e.g. "User Email"
	ColumnID    string `json:"column_id"`     // machine key, e.g. "EMAIL"
	StringValue string `json:"string_value"`
}

type GoogleLeadRequest struct {
	LeadID         string             `json:"lead_id"`
	CampaignID     int64              `json:"campaign_id"`
	AdGroupID      int64              `json:"adgroup_id"`
	CreativeID     int64              `json:"creative_id"`
	FormID         int64              `json:"form_id"`
	GCLID          string             `json:"gcl_id"`
	GoogleKey      string             `json:"google_key"`
	IsTest         bool               `json:"is_test"`
	APIVersion     string             `json:"api_version"`
	CreatedTime    string             `json:"created_time"`
	UserColumnData []GoogleLeadColumn `json:"user_column_data"`
}

type ConversionUploadRequest struct {
	ContactID        int64   `json:"contact_id"`
	ConversionAction string  `json:"conversion_action"`
	ConversionValue  float64 `json:"conversion_value,omitempty"`
	Currency         string  `json:"currency,omitempty"`
}

type CreateConversionActionRequest struct {
	Name         string `json:"name"`
	ResourceName string `json:"resource_name"`
}

// CreateConversionActionInGoogleRequest is used when the tenant wants Aurasell
// to create a brand-new conversion action inside their Google Ads account.
type CreateConversionActionInGoogleRequest struct {
	Name string `json:"name"`
}

type CreateEventMappingRequest struct {
	TriggerStage       string  `json:"trigger_stage"`
	ConversionActionID int64   `json:"conversion_action_id"`
	DefaultValue       float64 `json:"default_value"`
	Currency           string  `json:"currency"`
}

type UpdateStageRequest struct {
	DealStage string `json:"deal_stage"`
}

type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}
