package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"googleads-integration/internal/config"
	"googleads-integration/internal/database"
	"googleads-integration/internal/googleads"
	"googleads-integration/internal/models"
)

type MappingHandler struct {
	db                   *database.DB
	adsClient            *googleads.Client
	cfg                  *config.Config
	getCustomerID        func() string
	getManagerCustomerID func() string
}

func NewMappingHandler(db *database.DB, adsClient *googleads.Client, cfg *config.Config, getCustomerID func() string, getManagerCustomerID func() string) *MappingHandler {
	return &MappingHandler{db: db, adsClient: adsClient, cfg: cfg, getCustomerID: getCustomerID, getManagerCustomerID: getManagerCustomerID}
}

// --- Conversion Actions ---

func (h *MappingHandler) ListConversionActions(w http.ResponseWriter, r *http.Request) {
	actions, err := h.db.ListConversionActions()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false, Message: "failed to list conversion actions",
		})
		return
	}
	if actions == nil {
		actions = []models.ConversionAction{}
	}
	writeJSON(w, http.StatusOK, models.APIResponse{Success: true, Data: actions})
}

func (h *MappingHandler) CreateConversionAction(w http.ResponseWriter, r *http.Request) {
	var req models.CreateConversionActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "invalid request body",
		})
		return
	}

	if req.Name == "" || req.ResourceName == "" {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "name and resource_name are required",
		})
		return
	}

	action := &models.ConversionAction{Name: req.Name, ResourceName: req.ResourceName}
	id, err := h.db.CreateConversionAction(action)
	if err != nil {
		writeJSON(w, http.StatusConflict, models.APIResponse{
			Success: false, Message: "conversion action already exists or could not be created",
		})
		return
	}

	action.ID = id
	writeJSON(w, http.StatusCreated, models.APIResponse{
		Success: true, Message: "conversion action created", Data: action,
	})
}

func (h *MappingHandler) DeleteConversionAction(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "invalid id",
		})
		return
	}

	if err := h.db.DeleteConversionAction(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false, Message: "failed to delete",
		})
		return
	}

	writeJSON(w, http.StatusOK, models.APIResponse{Success: true, Message: "conversion action deleted"})
}

// --- Event Mappings ---

func (h *MappingHandler) ListEventMappings(w http.ResponseWriter, r *http.Request) {
	mappings, err := h.db.ListEventMappings()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false, Message: "failed to list event mappings",
		})
		return
	}
	if mappings == nil {
		mappings = []models.EventMapping{}
	}
	writeJSON(w, http.StatusOK, models.APIResponse{Success: true, Data: mappings})
}

func (h *MappingHandler) CreateEventMapping(w http.ResponseWriter, r *http.Request) {
	var req models.CreateEventMappingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "invalid request body",
		})
		return
	}

	if req.TriggerStage == "" || req.ConversionActionID == 0 {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "trigger_stage and conversion_action_id are required",
		})
		return
	}

	if _, err := h.db.GetConversionAction(req.ConversionActionID); err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "conversion action not found",
		})
		return
	}

	currency := req.Currency
	if currency == "" {
		currency = "USD"
	}

	mapping := &models.EventMapping{
		TriggerStage:       req.TriggerStage,
		ConversionActionID: req.ConversionActionID,
		DefaultValue:       req.DefaultValue,
		Currency:           currency,
	}

	id, err := h.db.CreateEventMapping(mapping)
	if err != nil {
		writeJSON(w, http.StatusConflict, models.APIResponse{
			Success: false, Message: "a mapping for this stage already exists",
		})
		return
	}

	mapping.ID = id
	writeJSON(w, http.StatusCreated, models.APIResponse{
		Success: true, Message: "event mapping created", Data: mapping,
	})
}

func (h *MappingHandler) DeleteEventMapping(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "invalid id",
		})
		return
	}

	if err := h.db.DeleteEventMapping(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false, Message: "failed to delete",
		})
		return
	}

	writeJSON(w, http.StatusOK, models.APIResponse{Success: true, Message: "event mapping deleted"})
}

// --- Google Ads live endpoints ---

// FetchGoogleAccounts returns all accessible Google Ads accounts for the
// connected OAuth token, enriched with descriptive names and account type.
func (h *MappingHandler) FetchGoogleAccounts(w http.ResponseWriter, r *http.Request) {
	// We need a fresh access token to call ListAccessibleCustomers.
	// The token func on the ads client handles refresh; call it directly via
	// the auth handler's GetValidToken which is wired as the client's tokenFunc.
	// Here we call ListAccessibleCustomers with a blank access token field and
	// rely on the fact that tokenFunc is called inside GetCustomersInfo per-request.
	// Instead, we expose an HTTP endpoint that the auth handler already stores the
	// token for — retrieve it from DB via the token func.
	accessToken, err := h.adsClient.GetAccessToken()
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, models.APIResponse{
			Success: false, Message: "not authenticated: " + err.Error(),
		})
		return
	}

	ids, err := h.adsClient.ListAccessibleCustomers(accessToken)
	if err != nil {
		log.Printf("FetchGoogleAccounts: ListAccessibleCustomers failed: %v", err)
		writeJSON(w, http.StatusBadGateway, models.APIResponse{
			Success: false, Message: "failed to list accounts: " + err.Error(),
		})
		return
	}

	accounts := h.adsClient.GetCustomersInfo(accessToken, ids)
	writeJSON(w, http.StatusOK, models.APIResponse{Success: true, Data: accounts})
}

// FetchGoogleConversionActions queries the connected Google Ads account for all
// UPLOAD_CLICKS conversion actions. The result is used to populate a dropdown in
// the UI so tenants can select an existing action rather than typing resource names.
func (h *MappingHandler) FetchGoogleConversionActions(w http.ResponseWriter, r *http.Request) {
	customerID := h.getCustomerID()
	if customerID == "" {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "No Google Ads account connected. Please connect your account first.",
		})
		return
	}

	actions, err := h.adsClient.ListConversionActions(customerID, h.getManagerCustomerID())
	if err != nil {
		log.Printf("Failed to list Google Ads conversion actions: %v", err)
		writeJSON(w, http.StatusBadGateway, models.APIResponse{
			Success: false, Message: "failed to fetch from Google Ads: " + err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, models.APIResponse{Success: true, Data: actions})
}

// CreateGoogleConversionAction creates a new UPLOAD_CLICKS conversion action directly
// inside the tenant's Google Ads account via the API, then saves it to the local DB
// so it's immediately available for event mapping.
func (h *MappingHandler) CreateGoogleConversionAction(w http.ResponseWriter, r *http.Request) {
	var req models.CreateConversionActionInGoogleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "invalid request body",
		})
		return
	}

	if req.Name == "" {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "name is required",
		})
		return
	}

	customerID := h.getCustomerID()
	if customerID == "" {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "No Google Ads account connected. Please connect your account first.",
		})
		return
	}

	resourceName, err := h.adsClient.CreateConversionAction(customerID, h.getManagerCustomerID(), req.Name)
	if err != nil {
		log.Printf("Failed to create Google Ads conversion action: %v", err)
		writeJSON(w, http.StatusBadGateway, models.APIResponse{
			Success: false, Message: "failed to create in Google Ads: " + err.Error(),
		})
		return
	}

	action := &models.ConversionAction{Name: req.Name, ResourceName: resourceName}
	id, err := h.db.CreateConversionAction(action)
	if err != nil {
		log.Printf("Created in Google Ads (%s) but failed to save locally: %v", resourceName, err)
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Message: "created in Google Ads but failed to save locally — resource name: " + resourceName,
		})
		return
	}

	action.ID = id
	log.Printf("Conversion action created in Google Ads and saved: name=%s resource=%s", req.Name, resourceName)

	writeJSON(w, http.StatusCreated, models.APIResponse{
		Success: true,
		Message: "conversion action created in Google Ads",
		Data:    action,
	})
}
