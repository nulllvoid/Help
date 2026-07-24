package whatsapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const apiBase = "https://graph.facebook.com/v19.0"

// Client sends outbound messages via the WhatsApp Cloud API.
type Client struct {
	phoneNumberID string
	accessToken   string
	httpClient    *http.Client
}

func NewClient(phoneNumberID, accessToken string) *Client {
	return &Client{
		phoneNumberID: phoneNumberID,
		accessToken:   accessToken,
		httpClient:    &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) send(body any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/%s/messages", apiBase, c.phoneNumberID)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.accessToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("whatsapp API error (%d): %s", resp.StatusCode, string(respBody))
	}
	return nil
}

// SendText sends a plain text reply.
func (c *Client) SendText(to, body string) error {
	return c.send(map[string]any{
		"messaging_product": "whatsapp",
		"to":                to,
		"type":              "text",
		"text":              map[string]string{"body": body},
	})
}

type Button struct {
	ID    string
	Title string
}

// SendInteractiveButtons sends up to three quick-reply buttons, used for
// the final confirm/cancel step so the user only ever taps.
func (c *Client) SendInteractiveButtons(to, bodyText string, buttons []Button) error {
	waButtons := make([]map[string]any, 0, len(buttons))
	for _, b := range buttons {
		waButtons = append(waButtons, map[string]any{
			"type": "reply",
			"reply": map[string]string{
				"id":    b.ID,
				"title": b.Title,
			},
		})
	}

	return c.send(map[string]any{
		"messaging_product": "whatsapp",
		"to":                to,
		"type":              "interactive",
		"interactive": map[string]any{
			"type": "button",
			"body": map[string]string{"text": bodyText},
			"action": map[string]any{
				"buttons": waButtons,
			},
		},
	})
}

type ListRow struct {
	ID          string
	Title       string
	Description string
}

// SendInteractiveList sends a Meta Interactive List Message, used for the
// "choose a restaurant / dish" step so the user only ever taps, never types.
func (c *Client) SendInteractiveList(to, bodyText, buttonLabel, sectionTitle string, rows []ListRow) error {
	waRows := make([]map[string]string, 0, len(rows))
	for _, r := range rows {
		waRows = append(waRows, map[string]string{
			"id":          r.ID,
			"title":       r.Title,
			"description": r.Description,
		})
	}

	return c.send(map[string]any{
		"messaging_product": "whatsapp",
		"to":                to,
		"type":              "interactive",
		"interactive": map[string]any{
			"type": "list",
			"body": map[string]string{"text": bodyText},
			"action": map[string]any{
				"button": buttonLabel,
				"sections": []map[string]any{
					{
						"title": sectionTitle,
						"rows":  waRows,
					},
				},
			},
		},
	})
}
