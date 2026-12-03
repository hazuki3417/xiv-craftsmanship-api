package repository

import "errors"

// ErrRecipeNotFound means the requested recipe is definitively absent from the
// current (refreshed) crafts view, not a temporary database failure.
var ErrRecipeNotFound = errors.New("recipe not found")
