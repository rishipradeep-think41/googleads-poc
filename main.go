package main

import (
	"log"
	"net/http"
	"os"

	"googleads-integration/internal/config"
	"googleads-integration/internal/database"
	"googleads-integration/internal/googleads"
	"googleads-integration/internal/handlers"
	"googleads-integration/internal/middleware"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Printf("Warning: %v (some features may not work)", err)
		if cfg == nil {
			cfg = &config.Config{Port: "8080"}
		}
	}

	db, err := database.New("googleads.db")
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// tokenFunc is a forward reference so authHandler and adsClient can reference each other
	var tokenFunc func() (string, error)
	adsClient := googleads.NewClient(cfg.GoogleAdsDevToken, func() (string, error) {
		return tokenFunc()
	})

	authHandler := handlers.NewAuthHandler(db, cfg, adsClient)
	tokenFunc = authHandler.GetValidToken

	webhookHandler := handlers.NewWebhookHandler(db)
	conversionHandler := handlers.NewConversionHandler(db, adsClient, cfg, authHandler.GetCustomerID, authHandler.GetManagerCustomerID)
	contactHandler := handlers.NewContactHandler(db, conversionHandler)
	mappingHandler := handlers.NewMappingHandler(db, adsClient, cfg, authHandler.GetCustomerID, authHandler.GetManagerCustomerID)

	mux := http.NewServeMux()

	// OAuth2
	mux.HandleFunc("GET /auth/google", authHandler.GoogleLogin)
	mux.HandleFunc("GET /auth/google/callback", authHandler.GoogleCallback)
	mux.HandleFunc("GET /auth/status", authHandler.AuthStatus)
	mux.HandleFunc("DELETE /auth/google", authHandler.Disconnect)
	mux.HandleFunc("POST /auth/customer-id", authHandler.SetCustomerID)

	// Webhooks
	mux.HandleFunc("POST /webhooks/website-lead", webhookHandler.WebsiteLead)
	mux.HandleFunc("POST /webhooks/google-lead", webhookHandler.GoogleLead)
	// Google sends HEAD/GET to verify the endpoint is reachable before activating the webhook
	mux.HandleFunc("HEAD /webhooks/google-lead", webhookHandler.GoogleLeadVerify)
	mux.HandleFunc("GET /webhooks/google-lead", webhookHandler.GoogleLeadVerify)

	// Conversions
	mux.HandleFunc("POST /conversions/upload", conversionHandler.Upload)

	// Contacts
	mux.HandleFunc("GET /contacts", contactHandler.List)
	mux.HandleFunc("GET /contacts/{id}", contactHandler.Get)
	mux.HandleFunc("PATCH /contacts/{id}/stage", contactHandler.UpdateStage)

	// Conversion Actions (local registry)
	mux.HandleFunc("GET /conversion-actions", mappingHandler.ListConversionActions)
	mux.HandleFunc("POST /conversion-actions", mappingHandler.CreateConversionAction)
	mux.HandleFunc("DELETE /conversion-actions/{id}", mappingHandler.DeleteConversionAction)

	// Google Ads live — accounts, conversion actions
	mux.HandleFunc("GET /google-ads/accounts", mappingHandler.FetchGoogleAccounts)
	mux.HandleFunc("GET /google-ads/conversion-actions", mappingHandler.FetchGoogleConversionActions)
	mux.HandleFunc("POST /google-ads/conversion-actions", mappingHandler.CreateGoogleConversionAction)

	// Event Mappings (CRM stage → conversion action)
	mux.HandleFunc("GET /event-mappings", mappingHandler.ListEventMappings)
	mux.HandleFunc("POST /event-mappings", mappingHandler.CreateEventMapping)
	mux.HandleFunc("DELETE /event-mappings/{id}", mappingHandler.DeleteEventMapping)

	// Serve frontend
	mux.Handle("GET /", http.FileServer(http.Dir("web")))

	handler := middleware.Logging(middleware.CORS(mux))

	addr := ":" + cfg.Port
	log.Printf("Server starting on http://localhost%s", addr)
	log.Printf("Dashboard: http://localhost%s", addr)

	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("Server failed: %v", err)
		os.Exit(1)
	}
}
