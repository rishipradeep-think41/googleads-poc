package googleads

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const baseURL = "https://googleads.googleapis.com/v19"

type Client struct {
	httpClient     *http.Client
	developerToken string
	tokenFunc      func() (string, error)
}

func NewClient(developerToken string, tokenFunc func() (string, error)) *Client {
	return &Client{
		httpClient:     &http.Client{Timeout: 30 * time.Second},
		developerToken: developerToken,
		tokenFunc:      tokenFunc,
	}
}

// UserIdentifier holds one hashed PII field for Enhanced Conversions for Leads.
type UserIdentifier struct {
	HashedEmail       string `json:"hashedEmail,omitempty"`
	HashedPhoneNumber string `json:"hashedPhoneNumber,omitempty"`
}

type ClickConversion struct {
	GCLID            string           `json:"gclid,omitempty"`
	ConversionAction string           `json:"conversionAction"`
	ConversionTime   string           `json:"conversionDateTime"`
	Value            float64          `json:"conversionValue,omitempty"`
	Currency         string           `json:"currencyCode,omitempty"`
	UserIdentifiers  []UserIdentifier `json:"userIdentifiers,omitempty"`
	Consent          *Consent         `json:"consent,omitempty"`
}

type Consent struct {
	AdUserData      string `json:"adUserData,omitempty"`
	AdPersonalization string `json:"adPersonalization,omitempty"`
}

type uploadRequest struct {
	Conversions    []ClickConversion `json:"conversions"`
	PartialFailure bool              `json:"partialFailure"`
}

type UploadResult struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Method  string `json:"method"`
}

// BuildConversion constructs a ClickConversion with dual identification.
// Uses GCLID when available, and always adds hashed user identifiers
// (email, phone) for Enhanced Conversions for Leads.
func BuildConversion(gclid, email, phone, conversionActionResource, conversionTime string, value float64, currency string) ClickConversion {
	conv := ClickConversion{
		ConversionAction: conversionActionResource,
		ConversionTime:   conversionTime,
		Value:            value,
		Currency:         currency,
		Consent: &Consent{
			AdUserData:      "GRANTED",
			AdPersonalization: "GRANTED",
		},
	}

	if gclid != "" {
		conv.GCLID = gclid
	}

	var identifiers []UserIdentifier
	if email != "" {
		identifiers = append(identifiers, UserIdentifier{
			HashedEmail: NormalizeAndHashEmail(email),
		})
	}
	if phone != "" {
		identifiers = append(identifiers, UserIdentifier{
			HashedPhoneNumber: NormalizeAndHashPhone(phone),
		})
	}
	if len(identifiers) > 0 {
		conv.UserIdentifiers = identifiers
	}

	return conv
}

// UploadClickConversion sends an offline conversion event to Google Ads.
func (c *Client) UploadClickConversion(customerID string, conv ClickConversion) (*UploadResult, error) {
	custID := strings.ReplaceAll(customerID, "-", "")

	payload := uploadRequest{
		Conversions:    []ClickConversion{conv},
		PartialFailure: true,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/customers/%s:uploadClickConversions", baseURL, custID)

	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	accessToken, err := c.tokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("developer-token", c.developerToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	method := "enhanced_conversions_for_leads"
	if conv.GCLID != "" {
		method = "gclid+enhanced_conversions"
	}

	if resp.StatusCode != http.StatusOK {
		return &UploadResult{
			Success: false,
			Message: fmt.Sprintf("Google Ads API returned %d: %s", resp.StatusCode, string(respBody)),
			Method:  method,
		}, nil
	}

	return &UploadResult{
		Success: true,
		Message: "conversion uploaded successfully",
		Method:  method,
	}, nil
}
