package wikijs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type WikiClient struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func NewWikiClient(url, token string) *WikiClient {
	return &WikiClient{
		BaseURL: url,
		Token:   token,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (w *WikiClient) CreatePage(path string, content string, title string) error {
	query := `
	mutation($path: String!, $content: String!, $title: String!) {
		pages {
			create(
				content: $content
				description: ""
				editor: "markdown"
				isPrivate: false
				isPublished: true
				locale: "en"
				path: $path
				tags: ["proxmox"]
				title: $title
			) {
				responseResult {
					succeeded
					errorCode
					slug
					message
				}
			}
		}
	}`

	variables := map[string]interface{}{
		"path":    path,
		"content": content,
		"title":   title,
	}

	return w.executeGraphQL(query, variables)
}

func (w *WikiClient) UpdatePage(path string, content string) error {
	pageID, err := w.getPageID(path)
	if err != nil {
		return err
	}

	query := `
	mutation($id: Int!, $content: String!) {
		pages {
			update(
				id: $id
				content: $content
				isPublished: true
				locale: "en"
				tags: []
			) {
				responseResult {
					succeeded
					message
				}
			}
		}
	}`

	variables := map[string]interface{}{
		"id":      pageID,
		"content": content,
	}

	return w.executeGraphQL(query, variables)
}

func (w *WikiClient) MovePage(oldPath string, newPath string) error {
	pageID, err := w.getPageID(oldPath)
	if err != nil {
		return err
	}

	query := `
	mutation($id: Int!, $destinationPath: String!) {
		pages {
			move(
				id: $id
				destinationPath: $destinationPath
				locale: "en"
			) {
				responseResult {
					succeeded
					message
				}
			}
		}
	}`

	variables := map[string]interface{}{
		"id":              pageID,
		"destinationPath": newPath,
	}

	return w.executeGraphQL(query, variables)
}

func (w *WikiClient) DeletePage(path string) error {
	pageID, err := w.getPageID(path)
	if err != nil {
		return err
	}

	query := `
	mutation($id: Int!) {
		pages {
			delete(
				id: $id
			) {
				responseResult {
					succeeded
					message
				}
			}
		}
	}`

	variables := map[string]interface{}{
		"id": pageID,
	}

	return w.executeGraphQL(query, variables)
}

func (w *WikiClient) GetPageIDForTest(path string) (int, error) {
	return w.getPageID(path)
}

// Ping verifies that the endpoint and token can run a pages query.
func (w *WikiClient) Ping() error {
	_, err := w.getPageID("__pve2wiki_probe__")
	if err != nil && strings.Contains(err.Error(), "page not found") {
		return nil
	}
	return err
}

func (w *WikiClient) getPageID(path string) (int, error) {
	query := `
	query {
		pages {
			list {
				id
				path
			}
		}
	}`

	payload := map[string]interface{}{
		"query": query,
	}
	body, _ := json.Marshal(payload)

	req, _ := http.NewRequest("POST", w.BaseURL, bytes.NewBuffer(body))
	req.Header.Set("Authorization", "Bearer "+w.Token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := w.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("getPageID failed: status %d, body: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
		Data struct {
			Pages struct {
				List []struct {
					ID   int    `json:"id"`
					Path string `json:"path"`
				} `json:"list"`
			} `json:"pages"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, fmt.Errorf("getPageID failed to parse: %v", err)
	}

	if len(result.Errors) > 0 {
		return 0, fmt.Errorf("GraphQL error: %s", result.Errors[0].Message)
	}

	for _, p := range result.Data.Pages.List {
		if p.Path == path {
			return p.ID, nil
		}
	}
	return 0, fmt.Errorf("page not found: %s", path)
}

func (w *WikiClient) executeGraphQL(query string, variables map[string]interface{}) error {
	payload := map[string]interface{}{
		"query":     query,
		"variables": variables,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", w.BaseURL, bytes.NewBuffer(body))
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Bearer "+w.Token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := w.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return fmt.Errorf("GraphQL error: status code %d, body: %s", resp.StatusCode, string(bodyBytes))
	}

	var result map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return fmt.Errorf("failed to parse response: %v", err)
	}

	if errors, ok := result["errors"].([]interface{}); ok && len(errors) > 0 {
		errMsg := ""
		for _, e := range errors {
			if errMap, ok := e.(map[string]interface{}); ok {
				errMsg += fmt.Sprintf("%v ", errMap["message"])
			}
		}
		return fmt.Errorf("GraphQL errors: %s", errMsg)
	}

	if data, ok := result["data"].(map[string]interface{}); ok {
		if pages, ok := data["pages"].(map[string]interface{}); ok {
			for mutationName, mutationValue := range pages {
				if mutationValue == nil {
					return fmt.Errorf("Wiki.js mutation '%s' returned null", mutationName)
				}
				mutationMap, ok := mutationValue.(map[string]interface{})
				if !ok {
					return fmt.Errorf("Wiki.js mutation '%s' returned unexpected response type", mutationName)
				}
				if responseResult, ok := mutationMap["responseResult"].(map[string]interface{}); ok {
					if succeeded, ok := responseResult["succeeded"].(bool); ok && !succeeded {
						if msg, ok := responseResult["message"].(string); ok && msg != "" {
							return fmt.Errorf("Wiki.js %s failed: %s", mutationName, msg)
						}
					}
				}
			}
		}
	}

	return nil
}
