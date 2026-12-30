package scryfall

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const oracleTagLines = `{"object":"tag","id":"a","label":"Ramp","slug":"ramp","parent_ids":[],"taggings":[{"oracle_id":"card-1","weight":"median"},{"oracle_id":"card-2","weight":"strong"}]}
{"object":"tag","id":"b","label":"mana rock","slug":"mana-rock","parent_ids":["a"],"taggings":[]}
`

func gzipped(t *testing.T, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	_, err := w.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return buf.Bytes()
}

// fakeBulk serves a bulk data index pointing at file, and records the headers
// of every request.
func fakeBulk(t *testing.T, status int, file []byte) *[]http.Header {
	t.Helper()
	var headers []http.Header
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = append(headers, r.Header.Clone())
		if r.URL.Path == "/bulk-data" {
			_, _ = w.Write([]byte(`{"data":[{"type":"oracle_cards","jsonl_download_uri":"` + server.URL + `/cards"},{"type":"oracle_tags","jsonl_download_uri":"` + server.URL + `/tags"}]}`))
			return
		}
		assert.Equal(t, "/tags", r.URL.Path)
		w.WriteHeader(status)
		_, _ = w.Write(file)
	}))
	t.Cleanup(server.Close)

	original := bulkDataURL
	bulkDataURL = server.URL + "/bulk-data"
	t.Cleanup(func() { bulkDataURL = original })
	return &headers
}

func TestOracleTags(t *testing.T) {
	headers := fakeBulk(t, http.StatusOK, gzipped(t, oracleTagLines))

	tags, err := NewClient().OracleTags(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []OracleTag{
		{ID: "a", Label: "Ramp", Slug: "ramp", ParentIDs: []string{}, OracleIDs: []string{"card-1", "card-2"}},
		{ID: "b", Label: "mana rock", Slug: "mana-rock", ParentIDs: []string{"a"}},
	}, tags)
	require.Len(t, *headers, 2)
	for _, h := range *headers {
		assert.Equal(t, userAgent, h.Get("User-Agent"))
		assert.NotEmpty(t, h.Get("Accept"))
	}
}

func TestOracleTags_Unreadable(t *testing.T) {
	whole := gzipped(t, oracleTagLines)
	for name, tc := range map[string]struct {
		status int
		file   []byte
	}{
		"error status": {http.StatusNotFound, whole},
		"not gzip":     {http.StatusOK, []byte(oracleTagLines)},
		"cut short":    {http.StatusOK, whole[:len(whole)-6]},
		"not json":     {http.StatusOK, gzipped(t, "<html>")},
		"not a tag":    {http.StatusOK, gzipped(t, `{"object":"error"}`)},
	} {
		t.Run(name, func(t *testing.T) {
			fakeBulk(t, tc.status, tc.file)

			_, err := NewClient().OracleTags(context.Background())

			assert.Error(t, err)
		})
	}
}
