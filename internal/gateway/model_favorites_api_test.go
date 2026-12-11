package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	model_favorites "github.com/zhyzx35607/llm-router-gateway/gateway/model_favorites"
)

func TestModelFavoritesAPIStoresConfiguredModelIDs(t *testing.T) {
	upstream := httptest.NewServer(http.NotFoundHandler())
	defer upstream.Close()

	path := filepath.Join(t.TempDir(), "model-favorites.json")
	favorites, err := model_favorites.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	config := testConfig(upstream.URL, "")
	config.ModelFavoritesStore = favorites
	server := httptest.NewServer(New(config))
	defer server.Close()

	modelID := modelCompareID(New(config).modelList[0])
	request, err := http.NewRequest(http.MethodPut, server.URL+"/dashboard/api/model-favorites", strings.NewReader(`{"models":["`+modelID+`"]}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Models []string `json:"models"`
	}
	decodeErr := json.NewDecoder(response.Body).Decode(&saved)
	response.Body.Close()
	if decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if response.StatusCode != http.StatusOK || !reflect.DeepEqual(saved.Models, []string{modelID}) {
		t.Fatalf("save favorites response = %d %+v", response.StatusCode, saved)
	}

	reopened, err := model_favorites.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.List(); !reflect.DeepEqual(got, []string{modelID}) {
		t.Fatalf("persisted favorite IDs = %v, want [%s]", got, modelID)
	}

	response, err = http.Get(server.URL + "/dashboard/api/model-favorites")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var loaded struct {
		Models []string `json:"models"`
	}
	if err := json.NewDecoder(response.Body).Decode(&loaded); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !reflect.DeepEqual(loaded.Models, []string{modelID}) {
		t.Fatalf("load favorites response = %d %+v", response.StatusCode, loaded)
	}
}
