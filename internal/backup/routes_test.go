package backup

import (
	"net/http"
	"testing"
)

func TestRegisterRoutesHasNoConflicts(t *testing.T) {
	RegisterRoutes(http.NewServeMux(), nil, NewService(nil, nil), nil)
}
