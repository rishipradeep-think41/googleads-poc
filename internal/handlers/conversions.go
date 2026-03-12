package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"googleads-integration/internal/config"
	"googleads-integration/internal/database"
	"googleads-integration/internal/googleads"
	"googleads-integration/internal/models"
)

type ConversionHandler struct {
	db                   *database.DB
	client               *googleads.Client
	cfg                  *config.Config
	getCustomerID        func() string
	getManagerCustomerID func() string
}

func NewConversionHandler(db *database.DB, client *googleads.Client, cfg *config.Config, getCustomerID func() string, getManagerCustomerID func() string) *ConversionHandler {
	return &ConversionHandler{
		db:                   db,
		client:               client,
		cfg:                  cfg,
		getCustomerID:        getCustomerID,
		getManagerCustomerID: getManagerCustomerID,
	}
}

// Upload sends an offline conversion event to Google Ads for a given contact.
// Uses dual identification: GCLID when available + hashed email/phone (Enhanced Conversions for Leads).
func (h *ConversionHandler) Upload(w http.ResponseWriter, r *http.Request) {
	var req models.ConversionUploadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "invalid request body",
		})
		return
	}

	if req.ContactID == 0 || req.ConversionAction == "" {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "contact_id and conversion_action (resource name) are required",
		})
		return
	}

	contact, err := h.db.GetContact(req.ContactID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, models.APIResponse{
			Success: false,
			Message: "contact not found",
		})
		return
	}

	if contact.GCLID == "" && contact.Email == "" && contact.Phone == "" {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false,
			Message: "contact has no GCLID, email, or phone — at least one identifier is required",
		})
		return
	}

	if contact.ConversionUploaded {
		writeJSON(w, http.StatusConflict, models.APIResponse{
			Success: false,
			Message: "conversion already uploaded for this contact",
		})
		return
	}

	currency := req.Currency
	if currency == "" {
		currency = "USD"
	}

	conv := googleads.BuildConversion(
		contact.GCLID,
		contact.Email,
		contact.Phone,
		req.ConversionAction,
		time.Now().Format("2006-01-02 15:04:05-07:00"),
		req.ConversionValue,
		currency,
	)

	result, err := h.client.UploadClickConversion(h.getCustomerID(), h.getManagerCustomerID(), conv)
	if err != nil {
		log.Printf("Conversion upload failed for contact %d: %v", req.ContactID, err)
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Message: "failed to upload conversion: " + err.Error(),
		})
		return
	}

	if !result.Success {
		log.Printf("Google Ads rejected conversion for contact %d: %s", req.ContactID, result.Message)
		writeJSON(w, http.StatusBadGateway, models.APIResponse{
			Success: false,
			Message: result.Message,
		})
		return
	}

	if err := h.db.MarkConversionUploaded(contact.ID); err != nil {
		log.Printf("Warning: conversion uploaded but failed to mark in DB: %v", err)
	}

	log.Printf("Conversion uploaded: contact=%d method=%s action=%s", contact.ID, result.Method, req.ConversionAction)

	writeJSON(w, http.StatusOK, models.APIResponse{
		Success: true,
		Message: "conversion uploaded to Google Ads",
		Data: map[string]interface{}{
			"contact_id":        contact.ID,
			"method":            result.Method,
			"gclid":             contact.GCLID,
			"has_user_ids":      contact.Email != "" || contact.Phone != "",
			"conversion_action": req.ConversionAction,
		},
	})
}

// UploadForContact is called internally (not via HTTP) when a stage change
// matches an event mapping. Returns nil if no error or no mapping found.
func (h *ConversionHandler) UploadForContact(contact *models.Contact, mapping *models.EventMapping) error {
	if contact.ConversionUploaded {
		return nil
	}

	if contact.GCLID == "" && contact.Email == "" && contact.Phone == "" {
		log.Printf("Auto-upload skipped for contact %d: no identifiers available", contact.ID)
		return nil
	}

	conv := googleads.BuildConversion(
		contact.GCLID,
		contact.Email,
		contact.Phone,
		mapping.ResourceName,
		time.Now().Format("2006-01-02 15:04:05-07:00"),
		mapping.DefaultValue,
		mapping.Currency,
	)

	result, err := h.client.UploadClickConversion(h.getCustomerID(), h.getManagerCustomerID(), conv)
	if err != nil {
		return err
	}

	if !result.Success {
		log.Printf("Auto-upload rejected for contact %d: %s", contact.ID, result.Message)
		return nil
	}

	if err := h.db.MarkConversionUploaded(contact.ID); err != nil {
		log.Printf("Warning: auto-upload succeeded but failed to mark in DB: %v", err)
	}

	log.Printf("Auto-upload conversion: contact=%d method=%s stage=%s action=%s",
		contact.ID, result.Method, mapping.TriggerStage, mapping.ConversionActionName)

	return nil
}
