package clienterror_test

import (
	"net/http"
	"testing"

	"github.com/godvlpr/universe-group-test/products/internal/clienterror"
)

const (
	internalErrorCode       = "internal_error"
	internalErrorMessage    = "internal server error"
	invalidIDCode           = "invalid_product_id"
	invalidIDMessage        = "invalid product id"
	invalidDescriptionCode  = "invalid_product_description"
	invalidDescriptionMsg   = "invalid product description"
	invalidLimitCode        = "invalid_limit"
	invalidLimitMessage     = "invalid limit"
	invalidNameCode         = "invalid_product_name"
	invalidNameMessage      = "invalid product name"
	invalidOffsetCode       = "invalid_offset"
	invalidOffsetMessage    = "invalid offset"
	invalidPriceCode        = "invalid_product_price"
	invalidPriceMessage     = "invalid product price"
	invalidRequestCode      = "invalid_request_body"
	invalidRequestMessage   = "invalid request body"
	nameAlreadyExistsCode   = "product_name_already_exists"
	nameAlreadyExistsMsg    = "product name already exists"
	productNotFoundCode     = "product_not_found"
	productNotFoundMessage  = "product not found"
	rateLimitedCode         = "rate_limited"
	rateLimitedMessage      = "rate limit exceeded"
	requestBodyTooLargeCode = "request_body_too_large"
	requestBodyTooLargeMsg  = "request body too large"
	requestHeadersLargeCode = "request_headers_too_large"
	requestHeadersLargeMsg  = "request headers too large"
	requestTimeoutCode      = "request_timeout"
	requestTimeoutMessage   = "request timeout"
	statusMismatchError     = "Status() = %d, want %d"
	errorStringMismatch     = "Error() = %q, want %q"
	responseCodeMismatch    = "Response().Code = %q, want %q"
	responseMessageMismatch = "Response().Message = %q, want %q"
)

func TestErrorConstructorsReturnClientSafeResponses(t *testing.T) {
	t.Parallel()

	for _, testCase := range append(generalClientErrorCases(), productClientErrorCases()...) {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if testCase.err.Status() != testCase.wantStatus {
				t.Fatalf(statusMismatchError, testCase.err.Status(), testCase.wantStatus)
			}

			if testCase.err.Error() != testCase.wantCode {
				t.Fatalf(errorStringMismatch, testCase.err.Error(), testCase.wantCode)
			}

			response := testCase.err.Response()
			if response.Code != testCase.wantCode {
				t.Fatalf(responseCodeMismatch, response.Code, testCase.wantCode)
			}

			if response.Message != testCase.wantMessage {
				t.Fatalf(responseMessageMismatch, response.Message, testCase.wantMessage)
			}
		})
	}
}

type clientErrorCase struct {
	name        string
	err         clienterror.Error
	wantStatus  int
	wantCode    string
	wantMessage string
}

func generalClientErrorCases() []clientErrorCase {
	return []clientErrorCase{
		{
			name:        "internal",
			err:         clienterror.Internal(),
			wantStatus:  http.StatusInternalServerError,
			wantCode:    internalErrorCode,
			wantMessage: internalErrorMessage,
		},
		{
			name:        "invalid request body",
			err:         clienterror.InvalidRequestBody(),
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestMessage,
		},
		{
			name:        "rate limited",
			err:         clienterror.RateLimited(),
			wantStatus:  http.StatusTooManyRequests,
			wantCode:    rateLimitedCode,
			wantMessage: rateLimitedMessage,
		},
		{
			name:        "request body too large",
			err:         clienterror.RequestBodyTooLarge(),
			wantStatus:  http.StatusRequestEntityTooLarge,
			wantCode:    requestBodyTooLargeCode,
			wantMessage: requestBodyTooLargeMsg,
		},
		{
			name:        "request headers too large",
			err:         clienterror.RequestHeadersTooLarge(),
			wantStatus:  http.StatusRequestHeaderFieldsTooLarge,
			wantCode:    requestHeadersLargeCode,
			wantMessage: requestHeadersLargeMsg,
		},
		{
			name:        "request timeout",
			err:         clienterror.RequestTimeout(),
			wantStatus:  http.StatusRequestTimeout,
			wantCode:    requestTimeoutCode,
			wantMessage: requestTimeoutMessage,
		},
	}
}

func productClientErrorCases() []clientErrorCase {
	return []clientErrorCase{
		{
			name:        "invalid product id",
			err:         clienterror.InvalidProductID(),
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidIDCode,
			wantMessage: invalidIDMessage,
		},
		{
			name:        "invalid product name",
			err:         clienterror.InvalidProductName(),
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidNameCode,
			wantMessage: invalidNameMessage,
		},
		{
			name:        "invalid product description",
			err:         clienterror.InvalidProductDescription(),
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidDescriptionCode,
			wantMessage: invalidDescriptionMsg,
		},
		{
			name:        "invalid product price",
			err:         clienterror.InvalidProductPrice(),
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidPriceCode,
			wantMessage: invalidPriceMessage,
		},
		{
			name:        "product name already exists",
			err:         clienterror.ProductNameAlreadyExists(),
			wantStatus:  http.StatusConflict,
			wantCode:    nameAlreadyExistsCode,
			wantMessage: nameAlreadyExistsMsg,
		},
		{
			name:        "invalid limit",
			err:         clienterror.InvalidLimit(),
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidLimitCode,
			wantMessage: invalidLimitMessage,
		},
		{
			name:        "invalid offset",
			err:         clienterror.InvalidOffset(),
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidOffsetCode,
			wantMessage: invalidOffsetMessage,
		},
		{
			name:        "product not found",
			err:         clienterror.ProductNotFound(),
			wantStatus:  http.StatusNotFound,
			wantCode:    productNotFoundCode,
			wantMessage: productNotFoundMessage,
		},
	}
}
