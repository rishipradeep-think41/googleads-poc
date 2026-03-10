package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"googleads-integration/internal/database"
	"googleads-integration/internal/models"
)

type ContactHandler struct {
	db                *database.DB
	conversionHandler *ConversionHandler
}

func NewContactHandler(db *database.DB, conversionHandler *ConversionHandler) *ContactHandler {
	return &ContactHandler{
		db:                db,
		conversionHandler: conversionHandler,
	}
}

func (h *ContactHandler) List(w http.ResponseWriter, r *http.Request) {
	contacts, err := h.db.ListContacts()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Message: "failed to list contacts",
		})
		return
	}

	if contacts == nil {
		contacts = []models.Contact{}
	}

	writeJSON(w, http.StatusOK, models.APIResponse{
		Success: true,
		Data:    contacts,
	})
}

func (h *ContactHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "invalid contact id",
		})
		return
	}

	contact, err := h.db.GetContact(id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, models.APIResponse{
			Success: false,
			Message: "contact not found",
		})
		return
	}

	writeJSON(w, http.StatusOK, models.APIResponse{
		Success: true,
		Data:    contact,
	})
}

// UpdateStage changes a contact's deal stage and auto-triggers a conversion
// upload if an event mapping is configured for the new stage.
func (h *ContactHandler) UpdateStage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "invalid contact id",
		})
		return
	}

	var req models.UpdateStageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "invalid request body",
		})
		return
	}

	if req.DealStage == "" {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "deal_stage is required",
		})
		return
	}

	if err := h.db.UpdateDealStage(id, req.DealStage); err != nil {
		writeJSON(w, http.StatusNotFound, models.APIResponse{
			Success: false,
			Message: err.Error(),
		})
		return
	}

	responseData := map[string]interface{}{
		"deal_stage":         req.DealStage,
		"conversion_triggered": false,
	}

	// Check if there's an event mapping for this stage → auto-trigger conversion
	mapping, err := h.db.GetEventMappingByStage(req.DealStage)
	if err == nil && mapping != nil {
		contact, err := h.db.GetContact(id)
		if err == nil && !contact.ConversionUploaded {
			if uploadErr := h.conversionHandler.UploadForContact(contact, mapping); uploadErr != nil {
				log.Printf("Auto-trigger conversion failed for contact %d: %v", id, uploadErr)
				responseData["conversion_error"] = uploadErr.Error()
			} else {
				responseData["conversion_triggered"] = true
				responseData["conversion_action"] = mapping.ConversionActionName
			}
		}
	} else if err != nil && err != sql.ErrNoRows {
		log.Printf("Error checking event mapping for stage %s: %v", req.DealStage, err)
	}

	writeJSON(w, http.StatusOK, models.APIResponse{
		Success: true,
		Message: "deal stage updated to " + req.DealStage,
		Data:    responseData,
	})
}
