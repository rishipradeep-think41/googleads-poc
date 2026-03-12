package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"googleads-integration/internal/database"
	"googleads-integration/internal/models"
)

type WebhookHandler struct {
	db *database.DB
}

func NewWebhookHandler(db *database.DB) *WebhookHandler {
	return &WebhookHandler{db: db}
}

// WebsiteLead handles form submissions from the company website.
// The website captures GCLID + UTM params and forwards them here.
func (h *WebhookHandler) WebsiteLead(w http.ResponseWriter, r *http.Request) {
	var req models.WebsiteLeadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "invalid request body",
		})
		return
	}

	if req.Name == "" && req.Email == "" {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "name or email is required",
		})
		return
	}

	contact := &models.Contact{
		Name:        req.Name,
		Email:       req.Email,
		Phone:       req.Phone,
		GCLID:       req.GCLID,
		LeadSource:  "website",
		UTMSource:   req.UTMSource,
		UTMMedium:   req.UTMMedium,
		UTMCampaign: req.UTMCampaign,
		UTMTerm:     req.UTMTerm,
		UTMContent:  req.UTMContent,
		DealStage:   "new",
	}

	id, err := h.db.CreateContact(contact)
	if err != nil {
		log.Printf("Failed to create website lead contact: %v", err)
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Message: "failed to create contact",
		})
		return
	}

	contact.ID = id
	log.Printf("Website lead created: id=%d email=%s gclid=%s", id, req.Email, req.GCLID)

	writeJSON(w, http.StatusCreated, models.APIResponse{
		Success: true,
		Message: "contact created from website lead",
		Data:    contact,
	})
}

// GoogleLeadVerify handles the HEAD/GET verification ping Google sends when you
// first configure a webhook URL in the Lead Form asset settings.
func (h *WebhookHandler) GoogleLeadVerify(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

// GoogleLead handles webhook events from Google Lead Form Ads.
// Google sends lead data in a specific format with user_column_data.
func (h *WebhookHandler) GoogleLead(w http.ResponseWriter, r *http.Request) {
	var req models.GoogleLeadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("GoogleLead: failed to parse body: %v", err)
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "invalid request body",
		})
		return
	}

	if req.LeadID == "" {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "lead_id is required",
		})
		return
	}

	name, email, phone := parseGoogleLeadColumns(req.UserColumnData)

	contact := &models.Contact{
		Name:       name,
		Email:      email,
		Phone:      phone,
		GCLID:      req.GCLID,
		LeadSource: "google_lead_form",
		LeadID:     req.LeadID,
		CampaignID: fmt.Sprintf("%d", req.CampaignID),
		AdGroupID:  fmt.Sprintf("%d", req.AdGroupID),
		DealStage:  "new",
	}

	id, err := h.db.CreateContact(contact)
	if err != nil {
		log.Printf("Failed to create Google lead contact: %v", err)
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Message: "failed to create contact",
		})
		return
	}

	contact.ID = id
	log.Printf("Google lead form contact created: id=%d lead_id=%s email=%s", id, req.LeadID, email)

	writeJSON(w, http.StatusOK, models.APIResponse{
		Success: true,
		Message: "contact created from Google lead form",
		Data:    contact,
	})
}

func parseGoogleLeadColumns(columns []models.GoogleLeadColumn) (name, email, phone string) {
	for _, col := range columns {
		// Google puts the machine key in column_id (e.g. "FULL_NAME", "EMAIL").
		// column_name is the human-readable label set in the Lead Form asset.
		id := strings.ToUpper(col.ColumnID)
		if id == "" {
			// Fallback: some older payloads only send column_name
			id = strings.ToUpper(strings.ReplaceAll(col.ColumnName, " ", "_"))
		}
		switch id {
		case "FULL_NAME":
			name = col.StringValue
		case "EMAIL":
			email = col.StringValue
		case "PHONE_NUMBER":
			phone = col.StringValue
		}
	}
	return
}
