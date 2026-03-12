package googleads

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

const baseURL = "https://googleads.googleapis.com/v23"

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

// GetAccessToken returns a valid access token using the configured token function.
func (c *Client) GetAccessToken() (string, error) {
	return c.tokenFunc()
}

// setHeaders applies the headers required on every Google Ads API request.
// loginCustomerID is the manager (MCC) account ID used for login-customer-id.
// When the caller has no manager account, loginCustomerID should equal the
// customer account being queried (direct-access mode).
func (c *Client) setHeaders(req *http.Request, accessToken, loginCustomerID string) {
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("developer-token", c.developerToken)
	req.Header.Set("login-customer-id", loginCustomerID)
	req.Header.Set("Content-Type", "application/json")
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

type accessibleCustomersResponse struct {
	ResourceNames []string `json:"resourceNames"`
}

// ListAccessibleCustomers returns the Google Ads customer IDs (without dashes)
// that the given access token has permission to access.
// This is called once after OAuth to auto-discover the customer ID.
func (c *Client) ListAccessibleCustomers(accessToken string) ([]string, error) {
	url := fmt.Sprintf("%s/customers:listAccessibleCustomers", baseURL)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("developer-token", c.developerToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google Ads API returned %d: %s", resp.StatusCode, string(body))
	}

	var result accessibleCustomersResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	// Strip "customers/" prefix to return bare IDs
	ids := make([]string, 0, len(result.ResourceNames))
	for _, rn := range result.ResourceNames {
		ids = append(ids, strings.TrimPrefix(rn, "customers/"))
	}
	return ids, nil
}

// CustomerInfo holds the human-readable details for a Google Ads account.
type CustomerInfo struct {
	ID              string `json:"id"`
	DescriptiveName string `json:"descriptive_name"`
	IsManager       bool   `json:"is_manager"`
	IsTestAccount   bool   `json:"is_test_account"`
}

type customerQueryResponse struct {
	Results []struct {
		Customer struct {
			ID              string `json:"id"`
			DescriptiveName string `json:"descriptiveName"`
			Manager         bool   `json:"manager"`
			TestAccount     bool   `json:"testAccount"`
		} `json:"customer"`
	} `json:"results"`
}

// GetCustomersInfo fetches the descriptive name and account type for each of the
// given customer IDs. All IDs are queried in parallel; those that fail are
// returned with just their ID and no name.
func (c *Client) GetCustomersInfo(accessToken string, customerIDs []string) []CustomerInfo {
	type indexedResult struct {
		idx  int
		info CustomerInfo
	}

	ch := make(chan indexedResult, len(customerIDs))

	for i, rawID := range customerIDs {
		go func(idx int, rawID string) {
			custID := strings.ReplaceAll(rawID, "-", "")
			fallback := CustomerInfo{ID: custID}

			payload := gaqlSearchRequest{
				Query: `SELECT customer.id, customer.descriptive_name, customer.manager, customer.test_account FROM customer LIMIT 1`,
			}
			body, _ := json.Marshal(payload)

			url := fmt.Sprintf("%s/customers/%s/googleAds:search", baseURL, custID)
			req, err := http.NewRequest("POST", url, bytes.NewReader(body))
			if err != nil {
				ch <- indexedResult{idx, fallback}
				return
			}

			req.Header.Set("Authorization", "Bearer "+accessToken)
			req.Header.Set("developer-token", c.developerToken)
			req.Header.Set("login-customer-id", custID)
			req.Header.Set("Content-Type", "application/json")

			resp, err := c.httpClient.Do(req)
			if err != nil {
				ch <- indexedResult{idx, fallback}
				return
			}
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				log.Printf("GetCustomersInfo: customer %s returned %d: %s", custID, resp.StatusCode, string(respBody))
				ch <- indexedResult{idx, fallback}
				return
			}

			var parsed customerQueryResponse
			if err := json.Unmarshal(respBody, &parsed); err != nil || len(parsed.Results) == 0 {
				ch <- indexedResult{idx, fallback}
				return
			}

			cust := parsed.Results[0].Customer
			ch <- indexedResult{idx, CustomerInfo{
				ID:              custID,
				DescriptiveName: cust.DescriptiveName,
				IsManager:       cust.Manager,
				IsTestAccount:   cust.TestAccount,
			}}
		}(i, rawID)
	}

	results := make([]CustomerInfo, len(customerIDs))
	for range customerIDs {
		r := <-ch
		results[r.idx] = r.info
	}
	return results
}

// GoogleConversionAction is a conversion action returned from the Google Ads API.
type GoogleConversionAction struct {
	ResourceName string `json:"resourceName"`
	Name         string `json:"name"`
	Status       string `json:"status"`
	Type         string `json:"type"`
}

type gaqlSearchRequest struct {
	Query string `json:"query"`
}

type gaqlSearchResponse struct {
	Results []struct {
		ConversionAction GoogleConversionAction `json:"conversionAction"`
	} `json:"results"`
}

// loginID returns managerCustomerID when non-empty (MCC access), otherwise
// falls back to custID for direct-access accounts.
func loginID(custID, managerCustomerID string) string {
	if managerCustomerID != "" {
		return strings.ReplaceAll(managerCustomerID, "-", "")
	}
	return custID
}

// ListConversionActions fetches all UPLOAD_CLICKS conversion actions from the
// customer's Google Ads account using the Google Ads Query Language (GAQL).
// managerCustomerID should be the MCC account ID; leave empty for direct access.
func (c *Client) ListConversionActions(customerID, managerCustomerID string) ([]GoogleConversionAction, error) {
	custID := strings.ReplaceAll(customerID, "-", "")

	payload := gaqlSearchRequest{
		Query: `SELECT conversion_action.resource_name, conversion_action.name, conversion_action.status, conversion_action.type FROM conversion_action WHERE conversion_action.type = 'UPLOAD_CLICKS' AND conversion_action.status != 'REMOVED' ORDER BY conversion_action.name`,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/customers/%s/googleAds:search", baseURL, custID)
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	accessToken, err := c.tokenFunc()
	if err != nil {
		return nil, fmt.Errorf("get access token: %w", err)
	}

	c.setHeaders(req, accessToken, loginID(custID, managerCustomerID))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google Ads API returned %d: %s", resp.StatusCode, string(respBody))
	}

	var result gaqlSearchResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	actions := make([]GoogleConversionAction, 0, len(result.Results))
	for _, r := range result.Results {
		actions = append(actions, r.ConversionAction)
	}
	return actions, nil
}

type createConversionActionPayload struct {
	Operations []createConversionOperation `json:"operations"`
}

type createConversionOperation struct {
	Create conversionActionCreate `json:"create"`
}

type conversionActionCreate struct {
	Name                          string        `json:"name"`
	Type                          string        `json:"type"`
	Category                      string        `json:"category"`
	Status                        string        `json:"status"`
	ClickThroughLookbackWindowDays int           `json:"clickThroughLookbackWindowDays"`
	ValueSettings                 valueSettings `json:"valueSettings"`
}

type valueSettings struct {
	DefaultValue         float64 `json:"defaultValue"`
	AlwaysUseDefaultValue bool   `json:"alwaysUseDefaultValue"`
}

type createConversionActionResponse struct {
	Results []struct {
		ResourceName string `json:"resourceName"`
	} `json:"results"`
}

// CreateConversionAction creates a new UPLOAD_CLICKS conversion action in Google Ads
// and returns the resource name (e.g. "customers/123/conversionActions/456").
// managerCustomerID should be the MCC account ID; leave empty for direct access.
func (c *Client) CreateConversionAction(customerID, managerCustomerID, name string) (string, error) {
	custID := strings.ReplaceAll(customerID, "-", "")

	payload := createConversionActionPayload{
		Operations: []createConversionOperation{{
			Create: conversionActionCreate{
				Name:     name,
				Type:     "UPLOAD_CLICKS",
				Category: "DEFAULT",
				Status:   "ENABLED",
				ClickThroughLookbackWindowDays: 90,
				ValueSettings: valueSettings{
					DefaultValue:         0,
					AlwaysUseDefaultValue: false,
				},
			},
		}},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/customers/%s/conversionActions:mutate", baseURL, custID)
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	accessToken, err := c.tokenFunc()
	if err != nil {
		return "", fmt.Errorf("get access token: %w", err)
	}

	c.setHeaders(req, accessToken, loginID(custID, managerCustomerID))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Google Ads API returned %d: %s", resp.StatusCode, string(respBody))
	}

	var result createConversionActionResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	if len(result.Results) == 0 {
		return "", fmt.Errorf("no resource name returned from Google Ads API")
	}

	return result.Results[0].ResourceName, nil
}

// UploadClickConversion sends an offline conversion event to Google Ads.
// managerCustomerID should be the MCC account ID; leave empty for direct access.
func (c *Client) UploadClickConversion(customerID, managerCustomerID string, conv ClickConversion) (*UploadResult, error) {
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

	c.setHeaders(req, accessToken, loginID(custID, managerCustomerID))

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
