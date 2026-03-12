package handlers

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"googleads-integration/internal/config"
	"googleads-integration/internal/database"
	"googleads-integration/internal/googleads"
	"googleads-integration/internal/models"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

type AuthHandler struct {
	db          *database.DB
	oauthConfig *oauth2.Config
	cfg         *config.Config
	adsClient   *googleads.Client
	stateToken  string
}

func NewAuthHandler(db *database.DB, cfg *config.Config, adsClient *googleads.Client) *AuthHandler {
	oauthCfg := &oauth2.Config{
		ClientID:     cfg.GoogleClientID,
		ClientSecret: cfg.GoogleClientSecret,
		RedirectURL:  cfg.GoogleRedirectURL,
		Scopes: []string{
			"https://www.googleapis.com/auth/adwords",
		},
		Endpoint: google.Endpoint,
	}

	return &AuthHandler{
		db:          db,
		oauthConfig: oauthCfg,
		cfg:         cfg,
		adsClient:   adsClient,
	}
}

// GoogleLogin redirects the user to Google's OAuth2 consent screen.
func (h *AuthHandler) GoogleLogin(w http.ResponseWriter, r *http.Request) {
	state := generateState()
	h.stateToken = state

	url := h.oauthConfig.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent"))
	http.Redirect(w, r, url, http.StatusTemporaryRedirect)
}

// GoogleCallback handles the OAuth2 callback from Google.
func (h *AuthHandler) GoogleCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	if state != h.stateToken {
		http.Error(w, "invalid state parameter", http.StatusBadRequest)
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "missing authorization code", http.StatusBadRequest)
		return
	}

	token, err := h.oauthConfig.Exchange(r.Context(), code)
	if err != nil {
		log.Printf("OAuth token exchange failed: %v", err)
		http.Error(w, "failed to exchange authorization code", http.StatusInternalServerError)
		return
	}

	log.Printf("=== OAuth access token (for manual curl): %s", token.AccessToken)
	log.Printf("=== curl command to verify accessible customers:")
	log.Printf(`=== curl -s -H "Authorization: Bearer %s" -H "developer-token: %s" https://googleads.googleapis.com/v19/customers:listAccessibleCustomers`, token.AccessToken, h.cfg.GoogleAdsDevToken)

	// Auto-discover all accessible customer IDs from the token.
	customerID := h.cfg.GoogleAdsCustomerID
	ids, err := h.adsClient.ListAccessibleCustomers(token.AccessToken)
	if err != nil {
		log.Printf("ListAccessibleCustomers error: %v", err)
	} else {
		log.Printf("ListAccessibleCustomers returned %d account(s): %v", len(ids), ids)
		if len(ids) > 0 {
			customerID = ids[0]
			log.Printf("Auto-selected first account as customer ID: %s", customerID)
		}
	}

	auth := &models.GoogleAuth{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		TokenExpiry:  token.Expiry,
		CustomerID:   customerID,
	}

	if err := h.db.SaveAuth(auth); err != nil {
		log.Printf("Failed to save auth tokens: %v", err)
		http.Error(w, "failed to save credentials", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/?auth=success", http.StatusTemporaryRedirect)
}

// AuthStatus returns the current authentication status.
func (h *AuthHandler) AuthStatus(w http.ResponseWriter, r *http.Request) {
	auth, err := h.db.GetAuth()
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusOK, models.APIResponse{
			Success: true,
			Data: map[string]interface{}{
				"connected":   false,
				"customer_id": "",
			},
		})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Message: "failed to check auth status",
		})
		return
	}

	writeJSON(w, http.StatusOK, models.APIResponse{
		Success: true,
		Data: map[string]interface{}{
			"connected":           true,
			"customer_id":         auth.CustomerID,
			"manager_customer_id": auth.ManagerCustomerID,
			"token_expiry":        auth.TokenExpiry.Format(time.RFC3339),
		},
	})
}

// SetCustomerID lets the user manually set the Google Ads customer ID and optional
// manager account ID (MCC) after connecting.
func (h *AuthHandler) SetCustomerID(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CustomerID        string `json:"customer_id"`
		ManagerCustomerID string `json:"manager_customer_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CustomerID == "" {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "customer_id is required",
		})
		return
	}

	auth, err := h.db.GetAuth()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, models.APIResponse{
			Success: false, Message: "no Google Ads account connected",
		})
		return
	}

	auth.CustomerID = req.CustomerID
	auth.ManagerCustomerID = req.ManagerCustomerID
	if err := h.db.SaveAuth(auth); err != nil {
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false, Message: "failed to save customer IDs",
		})
		return
	}

	log.Printf("Customer ID set to: %s, Manager Customer ID set to: %s", req.CustomerID, req.ManagerCustomerID)
	writeJSON(w, http.StatusOK, models.APIResponse{
		Success: true,
		Message: "Customer IDs saved",
		Data: map[string]string{
			"customer_id":         req.CustomerID,
			"manager_customer_id": req.ManagerCustomerID,
		},
	})
}

// Disconnect removes the stored Google Ads credentials.
func (h *AuthHandler) Disconnect(w http.ResponseWriter, r *http.Request) {
	if err := h.db.DeleteAuth(); err != nil {
		writeJSON(w, http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Message: "failed to disconnect",
		})
		return
	}

	writeJSON(w, http.StatusOK, models.APIResponse{
		Success: true,
		Message: "Google Ads account disconnected",
	})
}

// GetCustomerID returns the Google Ads client account ID (the account being queried).
func (h *AuthHandler) GetCustomerID() string {
	if auth, err := h.db.GetAuth(); err == nil && auth.CustomerID != "" {
		return auth.CustomerID
	}
	return h.cfg.GoogleAdsCustomerID
}

// GetManagerCustomerID returns the MCC (manager) account ID used as login-customer-id.
// Returns empty string when there is no manager account (direct-access mode).
func (h *AuthHandler) GetManagerCustomerID() string {
	if auth, err := h.db.GetAuth(); err == nil {
		return auth.ManagerCustomerID
	}
	return ""
}

// GetValidToken returns a valid access token, refreshing if necessary.
func (h *AuthHandler) GetValidToken() (string, error) {
	auth, err := h.db.GetAuth()
	if err != nil {
		return "", err
	}

	if time.Now().Before(auth.TokenExpiry) {
		return auth.AccessToken, nil
	}

	// Token expired — refresh it
	tokenSource := h.oauthConfig.TokenSource(nil, &oauth2.Token{
		RefreshToken: auth.RefreshToken,
	})

	newToken, err := tokenSource.Token()
	if err != nil {
		return "", err
	}

	if err := h.db.UpdateAuthTokens(newToken.AccessToken, newToken.Expiry); err != nil {
		log.Printf("Warning: failed to persist refreshed token: %v", err)
	}

	return newToken.AccessToken, nil
}

func generateState() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
