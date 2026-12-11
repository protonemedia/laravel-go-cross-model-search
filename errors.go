package crossmodelsearch

import (
	"errors"
	"fmt"
)

// ErrNoModels is the error of a search that runs without a model to search
// through.
var ErrNoModels = errors.New("crossmodelsearch: add a model to search through before running the search")

// ErrOrderByRelevance is the error of a search that orders by relevance while
// it searches through a relationship's columns.
var ErrOrderByRelevance = errors.New("crossmodelsearch: you can't order by relevance if you're searching through nested relations")

// MissingModelError is the error of a search whose model was gone when the
// search loaded it, because another request deleted or changed it between
// the two queries.
type MissingModelError struct {
	// Model is the model's type name, such as Post.
	Model string
	// Key is the model's key.
	Key string
}

// Error names the model and its key.
func (e *MissingModelError) Error() string {
	return fmt.Sprintf("crossmodelsearch: the %s with the key %s was gone when the search loaded it", e.Model, e.Key)
}
