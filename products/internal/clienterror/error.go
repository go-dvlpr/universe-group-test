// Package clienterror contains errors that are safe to return to API clients.
package clienterror

import "net/http"

const (
	codeInternalError          = "internal_error"
	codeInvalidProductID       = "invalid_product_id"
	codeInvalidProductDesc     = "invalid_product_description"
	codeInvalidProductName     = "invalid_product_name"
	codeInvalidProductPrice    = "invalid_product_price"
	codeInvalidRequestBody     = "invalid_request_body"
	codeInvalidLimit           = "invalid_limit"
	codeInvalidOffset          = "invalid_offset"
	codeProductNameExists      = "product_name_already_exists"
	codeProductNotFound        = "product_not_found"
	codeRateLimited            = "rate_limited"
	codeRequestBodyTooLarge    = "request_body_too_large"
	codeRequestHeadersTooLarge = "request_headers_too_large"
	codeRequestTimeout         = "request_timeout"

	messageInternalError          = "internal server error"
	messageInvalidProductID       = "invalid product id"
	messageInvalidProductDesc     = "invalid product description"
	messageInvalidProductName     = "invalid product name"
	messageInvalidProductPrice    = "invalid product price"
	messageInvalidRequestBody     = "invalid request body"
	messageInvalidLimit           = "invalid limit"
	messageInvalidOffset          = "invalid offset"
	messageProductNameExists      = "product name already exists"
	messageProductNotFound        = "product not found"
	messageRateLimited            = "rate limit exceeded"
	messageRequestBodyTooLarge    = "request body too large"
	messageRequestHeadersTooLarge = "request headers too large"
	messageRequestTimeout         = "request timeout"
)

// Error is a client-safe application error.
type Error struct {
	status  int
	code    string
	message string
}

// Response is the serialized error payload returned to API clients.
type Response struct {
	Code    string `example:"invalid_request_body" json:"code"`
	Message string `example:"invalid request body" json:"message"`
}

// Error returns the client-safe error code.
func (e Error) Error() string {
	return e.code
}

// Status returns the HTTP status code.
func (e Error) Status() int {
	return e.status
}

// Response returns the client-safe response payload.
func (e Error) Response() Response {
	return Response{
		Code:    e.code,
		Message: e.message,
	}
}

// Internal returns a generic internal server error.
func Internal() Error {
	return newError(http.StatusInternalServerError, codeInternalError, messageInternalError)
}

// InvalidProductID returns an invalid product id error.
func InvalidProductID() Error {
	return newError(http.StatusBadRequest, codeInvalidProductID, messageInvalidProductID)
}

// InvalidProductName returns an invalid product name error.
func InvalidProductName() Error {
	return newError(http.StatusBadRequest, codeInvalidProductName, messageInvalidProductName)
}

// InvalidProductDescription returns an invalid product description error.
func InvalidProductDescription() Error {
	return newError(http.StatusBadRequest, codeInvalidProductDesc, messageInvalidProductDesc)
}

// InvalidProductPrice returns an invalid product price error.
func InvalidProductPrice() Error {
	return newError(http.StatusBadRequest, codeInvalidProductPrice, messageInvalidProductPrice)
}

// ProductNameAlreadyExists returns a product name conflict error.
func ProductNameAlreadyExists() Error {
	return newError(http.StatusConflict, codeProductNameExists, messageProductNameExists)
}

// InvalidRequestBody returns an invalid request body error.
func InvalidRequestBody() Error {
	return newError(http.StatusBadRequest, codeInvalidRequestBody, messageInvalidRequestBody)
}

// InvalidLimit returns an invalid pagination limit error.
func InvalidLimit() Error {
	return newError(http.StatusBadRequest, codeInvalidLimit, messageInvalidLimit)
}

// InvalidOffset returns an invalid pagination offset error.
func InvalidOffset() Error {
	return newError(http.StatusBadRequest, codeInvalidOffset, messageInvalidOffset)
}

// ProductNotFound returns a product not found error.
func ProductNotFound() Error {
	return newError(http.StatusNotFound, codeProductNotFound, messageProductNotFound)
}

// RateLimited returns a too many requests error.
func RateLimited() Error {
	return newError(http.StatusTooManyRequests, codeRateLimited, messageRateLimited)
}

// RequestBodyTooLarge returns a request body limit error.
func RequestBodyTooLarge() Error {
	return newError(http.StatusRequestEntityTooLarge, codeRequestBodyTooLarge, messageRequestBodyTooLarge)
}

// RequestHeadersTooLarge returns a request header limit error.
func RequestHeadersTooLarge() Error {
	return newError(
		http.StatusRequestHeaderFieldsTooLarge,
		codeRequestHeadersTooLarge,
		messageRequestHeadersTooLarge,
	)
}

// RequestTimeout returns a request timeout error.
func RequestTimeout() Error {
	return newError(http.StatusRequestTimeout, codeRequestTimeout, messageRequestTimeout)
}

func newError(status int, code string, message string) Error {
	return Error{
		status:  status,
		code:    code,
		message: message,
	}
}
