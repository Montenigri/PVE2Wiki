package wikijs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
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
				page {
					id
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
	// First fetch the page ID by path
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

func (w *WikiClient) getPageID(path string) (int, error) {
	query := `
	query($path: String!) {
		pages {
			singleByPath(path: $path, locale: "en") {
				id
			}
		}
	}`
	variables := map[string]interface{}{"path": path}
	
	payload := map[string]interface{}{
		"query":     query,
		"variables": variables,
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

	var result struct {
		Data struct {
			Pages struct {
				SingleByPath struct {
					ID int `json:"id"`
				} `json:"singleByPath"`
			} `json:"pages"`
		} `json:"data"`
	}

	json.NewDecoder(resp.Body).Decode(&result)
	return result.Data.Pages.SingleByPath.ID, nil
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

	if resp.StatusCode != 200 {
		return fmt.Errorf("GraphQL error: status code %d", resp.StatusCode)
	}

	return nil
}
