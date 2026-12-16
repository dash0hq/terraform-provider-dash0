package client

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dash0 "github.com/dash0hq/dash0-api-client-go"
)

func TestUnmarshalSLO(t *testing.T) {
	jsonStr := `{"apiVersion":"openslo.com/v1","kind":"SLO","metadata":{"name":"test"},"spec":{"service":"checkout"}}`
	def, err := unmarshalSLO(jsonStr)
	require.NoError(t, err)
	assert.NotNil(t, def)
}

func TestUnmarshalSLO_Invalid(t *testing.T) {
	_, err := unmarshalSLO("not json")
	assert.Error(t, err)
}

func TestSLO_BuiltInAlertAnnotations(t *testing.T) {
	const storedSLO = `{"apiVersion":"openslo.com/v1","kind":"SLO","metadata":{"name":"checkout-availability",` +
		`"annotations":{"dash0.com/built-in-alert-enabled":"false","dash0.com/enable-default-check-rules":"false","dash0.com/window-start":"2026-12-16T09:00:00Z"}},` +
		`"spec":{"service":"checkout"}}`

	sentBodies := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			sentBodies <- body
		}
		_, _ = w.Write([]byte(storedSLO))
	}))
	t.Cleanup(server.Close)

	inner, err := dash0.NewClient(
		dash0.WithApiUrl(server.URL),
		dash0.WithAuthToken("auth_test-token"),
		dash0.WithUserAgent("test"),
	)
	require.NoError(t, err)
	c := &dash0Client{inner: inner, apiURL: server.URL}

	t.Run("update request", func(t *testing.T) {
		err := c.UpdateSLO(t.Context(), "tf_checkout", `{"apiVersion":"openslo.com/v1","kind":"SLO","metadata":{"name":"checkout-availability","annotations":{"dash0.com/enable-default-check-rules":"false"}},"spec":{"service":"checkout"}}`, "default")
		require.NoError(t, err)

		assert.Equal(t, map[string]string{"dash0.com/enable-default-check-rules": "false"}, sloAnnotations(t, string(<-sentBodies)))
	})

	t.Run("read response", func(t *testing.T) {
		got, err := c.GetSLO(t.Context(), "tf_checkout", "default")
		require.NoError(t, err)

		assert.Equal(t, map[string]string{
			"dash0.com/built-in-alert-enabled":     "false",
			"dash0.com/enable-default-check-rules": "false",
			"dash0.com/window-start":               "2026-12-16T09:00:00Z",
		}, sloAnnotations(t, got))
	})
}

// TestResolveSLO verifies that ResolveSLO resolves the id by matching on origin
// (read from metadata.labels."dash0.com/origin") and returns the library-built
// deep link including the dataset.
func TestResolveSLO(t *testing.T) {
	strPtr := func(s string) *string { return &s }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]dash0.SloDefinition{
			{
				ApiVersion: "openslo.com/v1",
				Kind:       "SLO",
				Metadata: dash0.SloMetadata{
					Name: "other",
					Labels: &dash0.SloLabels{
						Dash0Comid:     strPtr("11111111-1111-1111-1111-111111111111"),
						Dash0Comorigin: strPtr("tf_other"),
					},
				},
			},
			{
				ApiVersion: "openslo.com/v1",
				Kind:       "SLO",
				Metadata: dash0.SloMetadata{
					Name: "target",
					Labels: &dash0.SloLabels{
						Dash0Comid:     strPtr("33333333-3333-3333-3333-333333333333"),
						Dash0Comorigin: strPtr("tf_target"),
					},
				},
			},
		})
	}))
	t.Cleanup(server.Close)

	inner, err := dash0.NewClient(
		dash0.WithApiUrl(server.URL),
		dash0.WithAuthToken("auth_test-token"),
		dash0.WithUserAgent("test"),
	)
	require.NoError(t, err)

	c := &dash0Client{inner: inner, apiURL: "https://api.us-west-2.aws.dash0.com"}

	t.Run("match by origin returns id and library deep link with dataset", func(t *testing.T) {
		id, url, err := c.ResolveSLO(t.Context(), "tf_target", "production")
		require.NoError(t, err)
		assert.Equal(t, "33333333-3333-3333-3333-333333333333", id)
		assert.Equal(t, "https://app.dash0.com/goto/alerting/slos/details?dataset=production&slo_id=33333333-3333-3333-3333-333333333333", url)
	})

	t.Run("no match returns empty strings and no error", func(t *testing.T) {
		id, url, err := c.ResolveSLO(t.Context(), "tf_missing", "production")
		require.NoError(t, err)
		assert.Equal(t, "", id)
		assert.Equal(t, "", url)
	})
}

func sloAnnotations(t *testing.T, sloJSON string) map[string]string {
	t.Helper()
	var document struct {
		Metadata struct {
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	require.NoError(t, json.Unmarshal([]byte(sloJSON), &document), "SLO JSON:\n%s", sloJSON)
	return document.Metadata.Annotations
}
