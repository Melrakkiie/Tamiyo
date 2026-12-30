package scryfall

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var bulkDataURL = "https://api.scryfall.com/bulk-data"

// bulkTimeout covers a whole file, far longer than a lookup.
const bulkTimeout = 5 * time.Minute

// OracleTag is a Scryfall Tagger tag and the cards tagged with it directly.
type OracleTag struct {
	ID        string
	Slug      string
	Label     string
	ParentIDs []string
	OracleIDs []string
}

// OracleTags downloads the daily oracle_tags file, whose address is read from
// the bulk data index because it changes every day.
func (c *Client) OracleTags(ctx context.Context) ([]OracleTag, error) {
	address, err := c.bulkFileURL(ctx, "oracle_tags")
	if err != nil {
		return nil, err
	}

	body, err := c.getBulk(ctx, address)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = body.Close()
	}()
	unzipped, err := gzip.NewReader(body)
	if err != nil {
		return nil, fmt.Errorf("reading scryfall bulk file: %w", err)
	}

	var tags []OracleTag
	lines := json.NewDecoder(unzipped)
	for {
		var line struct {
			ID        string   `json:"id"`
			Slug      string   `json:"slug"`
			Label     string   `json:"label"`
			ParentIDs []string `json:"parent_ids"`
			Taggings  []struct {
				OracleID string `json:"oracle_id"`
			} `json:"taggings"`
		}
		// The gzip checksum is read before io.EOF, so a cut file is an error.
		if err := lines.Decode(&line); errors.Is(err, io.EOF) {
			return tags, nil
		} else if err != nil {
			return nil, fmt.Errorf("decoding scryfall bulk file: %w", err)
		}
		if line.ID == "" || line.Slug == "" {
			return nil, fmt.Errorf("scryfall bulk file: line %d is not a tag", len(tags)+1)
		}
		tag := OracleTag{ID: line.ID, Slug: line.Slug, Label: line.Label, ParentIDs: line.ParentIDs}
		for _, t := range line.Taggings {
			tag.OracleIDs = append(tag.OracleIDs, t.OracleID)
		}
		tags = append(tags, tag)
	}
}

func (c *Client) bulkFileURL(ctx context.Context, kind string) (string, error) {
	if err := collectionPacer.wait(ctx); err != nil {
		return "", err
	}
	body, err := c.getBulk(ctx, bulkDataURL)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = body.Close()
	}()
	var index struct {
		Data []struct {
			Type             string `json:"type"`
			JSONLDownloadURI string `json:"jsonl_download_uri"`
		} `json:"data"`
	}
	if err := json.NewDecoder(body).Decode(&index); err != nil {
		return "", fmt.Errorf("decoding scryfall bulk data index: %w", err)
	}
	for _, file := range index.Data {
		if file.Type == kind && file.JSONLDownloadURI != "" {
			return file.JSONLDownloadURI, nil
		}
	}
	return "", fmt.Errorf("scryfall bulk data index has no %s file", kind)
}

func (c *Client) getBulk(ctx context.Context, address string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("building scryfall request: %w", err)
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("User-Agent", userAgent)

	client := *c.httpClient
	client.Timeout = bulkTimeout
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling scryfall: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("scryfall returned status %d", resp.StatusCode)
	}
	return resp.Body, nil
}
