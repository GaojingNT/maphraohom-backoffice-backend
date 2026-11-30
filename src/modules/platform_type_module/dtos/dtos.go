package dtos

// CreatePlatformType is the JSON body of POST /api/v1/platform-types. Only the
// name is supplied — the backend derives the code, puts the platform last in
// the list and starts it active. The logo is uploaded afterwards through
// PUT /platform-types/:id/logo.
type CreatePlatformType struct {
	Name string `json:"name"`
}

// UpdatePlatformType is the JSON body of PUT /api/v1/platform-types/:id — a
// rename. Code, order, active flag and logo are never changed here.
type UpdatePlatformType struct {
	Name string `json:"name"`
}
