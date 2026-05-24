package handler

// CreateProductRequest is the payload for product creation.
type CreateProductRequest struct {
	Name        string `example:"Notebook"             json:"name"        maxLength:"120"  minLength:"2"`
	Description string `example:"A4 notebook for work" json:"description" maxLength:"2000" minLength:"10"`
	Price       string `example:"4.9900"               json:"price"       maxLength:"14"   minLength:"1"`
}

// ProductResponse is the public product representation.
type ProductResponse struct {
	ID          string `example:"018f8e64-7d00-7cc2-8f79-3250f8a8f001" json:"id"`
	Name        string `example:"Notebook"                             json:"name"`
	Description string `example:"A4 notebook"                          json:"description"`
	Price       string `example:"4.9900"                               json:"price"`
	CreatedAt   string `example:"2026-05-21T12:00:00Z"                 json:"created_at"`
	UpdatedAt   string `example:"2026-05-21T12:00:00Z"                 json:"updated_at"`
}

// ProductListResponse is the response for paginated product lists.
type ProductListResponse struct {
	Items  []ProductResponse `json:"items"`
	Limit  int32             `example:"20" json:"limit"`
	Offset int32             `example:"0"  json:"offset"`
}

// ErrorResponse is a standard error response.
type ErrorResponse struct {
	Code    string `example:"invalid_request_body" json:"code"`
	Message string `example:"invalid request body" json:"message"`
}
