package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"googleads-integration/internal/database"
	"googleads-integration/internal/models"
)

type MappingHandler struct {
	db *database.DB
}

func NewMappingHandler(db *database.DB) *MappingHandler {
	return &MappingHandler{db: db}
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
