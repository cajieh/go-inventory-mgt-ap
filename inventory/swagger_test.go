package inventory

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSwaggerUI(t *testing.T) {
	router, mock := setup(t)
	for _, path := range []string{"/swagger", "/swagger/"} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 302, res.Code)
		require.Equal(t, "/swagger/index.html", res.Header().Get("Location"))
	}
	for _, asset := range []string{
		"index.html", "index.css", "swagger-ui.css", "swagger-ui-bundle.js",
		"swagger-ui-standalone-preset.js", "swagger-initializer.js", "doc.json",
	} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest("GET", "/swagger/"+asset, nil))
		require.Equal(t, 200, res.Code, asset)
		require.NotEmpty(t, res.Body.Bytes(), asset)
		switch asset {
		case "index.html":
			require.Contains(t, res.Body.String(), "swagger-ui-bundle.js")
		case "doc.json":
			var spec struct {
				BasePath string
				Paths    map[string]map[string]json.RawMessage
			}
			require.NoError(t, json.Unmarshal(res.Body.Bytes(), &spec))
			require.Equal(t, "/api/v1", spec.BasePath)
			require.Contains(t, spec.Paths["/inventory"], "get")
			require.Contains(t, spec.Paths["/inventory"], "post")
			for _, method := range []string{"get", "put", "delete"} {
				require.Contains(t, spec.Paths["/inventory/{id}"], method)
			}
		}
	}

	// A full UI load leaves the API's five-request burst available.
	mock.ExpectQuery(listSQL).WillReturnRows(rows())
	for range 5 {
		request(t, router, "GET", collectionPath, "", 200)
	}
}
