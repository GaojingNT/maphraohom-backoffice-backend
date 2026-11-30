package dtos

// CreatePlatformType is the JSON body of POST /api/v1/platform-types. The
// logo is uploaded afterwards through PUT /platform-types/:id/logo.
type CreatePlatformType struct {
	// Code is the stable machine name (a-z, 0-9, "-", "_"; ≤ 30) — unique and
	// immutable once created.
	Code      string `json:"code"`
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
	// IsActive defaults to true when omitted.
	IsActive *bool `json:"isActive"`
}

// UpdatePlatformType is the JSON body of PUT /api/v1/platform-types/:id. The
// code and logo are never changed here.
type UpdatePlatformType struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
	IsActive  bool   `json:"isActive"`
}
